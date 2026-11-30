package database

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/experiment"
	"github.com/enoonc-sketch/GC-Studio/backend/migrations"
)

func TestDatabaseInitMigrateBackupRestore(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "gcstudio.db")
	backupDir := filepath.Join(tmp, "backups")
	ctx := context.Background()

	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	// First migration run applies v1 and v2.
	rep1, err := db.Migrate(ctx, backupDir)
	if err != nil {
		t.Fatalf("first Migrate failed: %v", err)
	}
	if len(rep1.AppliedVersions) != 2 || rep1.AppliedVersions[0] != 1 || rep1.AppliedVersions[1] != 2 {
		t.Fatalf("expected versions [1, 2] applied, got %+v", rep1)
	}

	// Second migration run is idempotent.
	rep2, err := db.Migrate(ctx, backupDir)
	if err != nil {
		t.Fatalf("second Migrate failed: %v", err)
	}
	if len(rep2.AppliedVersions) != 0 {
		t.Fatalf("expected no pending migrations, got %+v", rep2)
	}

	// Seed default system_config.
	if err := db.EnsureDefaultConfig(ctx, map[string]string{
		"unit_system": "SI",
		"app_version": "0.1.0",
	}); err != nil {
		t.Fatalf("EnsureDefaultConfig failed: %v", err)
	}

	cfgRepo := NewConfigRepo(db)
	val, err := cfgRepo.Get(ctx, "unit_system")
	if err != nil || val != "SI" {
		t.Fatalf("expected SI, got %q err=%v", val, err)
	}

	// Insert an experiment via repository.
	expRepo := NewExperimentRepo(db)
	exp1 := experiment.Experiment{
		ID:             "exp-001",
		Name:           "Baseline Run",
		Description:    "test snapshot",
		ModelID:        "M0",
		ModelVersion:   "1.0.0",
		ParamsSnapshot: json.RawMessage(`{"column_length_m":30}`),
		CreatedAt:      "2026-11-30T00:00:00Z",
		UpdatedAt:      "2026-11-30T00:00:00Z",
	}
	if err := expRepo.Create(ctx, exp1); err != nil {
		t.Fatalf("Create experiment failed: %v", err)
	}

	// Explicit backup.
	backupFile := filepath.Join(backupDir, "manual_backup.db")
	if err := db.Backup(ctx, backupFile); err != nil {
		t.Fatalf("Backup failed: %v", err)
	}

	// Mutate DB after backup.
	if err := cfgRepo.Set(ctx, "unit_system", "MUTATED"); err != nil {
		t.Fatalf("Set mutated config failed: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close before restore failed: %v", err)
	}

	// Restore backup and verify original state returns.
	if err := RestoreFile(backupFile, dbPath); err != nil {
		t.Fatalf("RestoreFile failed: %v", err)
	}
	db2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("reopen after restore failed: %v", err)
	}
	defer db2.Close()

	restoredVal, err := NewConfigRepo(db2).Get(ctx, "unit_system")
	if err != nil || restoredVal != "SI" {
		t.Fatalf("expected restored value SI, got %q err=%v", restoredVal, err)
	}
	restoredExp, err := NewExperimentRepo(db2).GetByID(ctx, "exp-001")
	if err != nil || restoredExp.Name != "Baseline Run" {
		t.Fatalf("expected restored experiment, got %+v err=%v", restoredExp, err)
	}
}

func TestAutoBackupBeforeUpgradeMigration(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "upgrade.db")
	backupDir := filepath.Join(tmp, "backups")
	ctx := context.Background()

	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer db.Close()

	if _, err := db.Migrate(ctx, backupDir); err != nil {
		t.Fatalf("initial Migrate failed: %v", err)
	}

	v1Bytes, err := migrations.FS.ReadFile("0001_init.sql")
	if err != nil {
		t.Fatalf("read 0001_init.sql failed: %v", err)
	}
	v2Bytes, err := migrations.FS.ReadFile("0002_column_library.sql")
	if err != nil {
		t.Fatalf("read 0002_column_library.sql failed: %v", err)
	}

	fsys := fstest.MapFS{
		"0001_init.sql":           {Data: v1Bytes},
		"0002_column_library.sql": {Data: v2Bytes},
		"0003_add_marker.sql":     {Data: []byte("INSERT OR IGNORE INTO system_config (key, value, updated_at) VALUES ('migrated_v3', 'true', '2026-11-30T00:00:00Z');")},
	}

	rep, err := db.MigrateFromFS(ctx, fsys, backupDir)
	if err != nil {
		t.Fatalf("upgrade MigrateFromFS failed: %v", err)
	}
	if len(rep.AppliedVersions) != 1 || rep.AppliedVersions[0] != 3 {
		t.Fatalf("expected version [3] applied, got %+v", rep)
	}
	if rep.BackupPath == "" {
		t.Fatalf("expected automatic pre-migration backup path")
	}
	if _, err := os.Stat(rep.BackupPath); err != nil {
		t.Fatalf("expected backup file to exist at %s: %v", rep.BackupPath, err)
	}
}
