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

	rep1, err := db.Migrate(ctx, backupDir)
	if err != nil {
		t.Fatalf("first Migrate failed: %v", err)
	}
	if len(rep1.AppliedVersions) != 10 || rep1.AppliedVersions[0] != 1 || rep1.AppliedVersions[1] != 2 || rep1.AppliedVersions[2] != 3 || rep1.AppliedVersions[3] != 4 || rep1.AppliedVersions[4] != 5 || rep1.AppliedVersions[5] != 6 || rep1.AppliedVersions[6] != 7 || rep1.AppliedVersions[7] != 8 || rep1.AppliedVersions[8] != 9 || rep1.AppliedVersions[9] != 10 {
		t.Fatalf("expected versions [1, 2, 3, 4, 5, 6, 7, 8, 9, 10] applied, got %+v", rep1)
	}

	rep2, err := db.Migrate(ctx, backupDir)
	if err != nil {
		t.Fatalf("second Migrate failed: %v", err)
	}
	if len(rep2.AppliedVersions) != 0 {
		t.Fatalf("expected no pending migrations, got %+v", rep2)
	}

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

	backupFile := filepath.Join(backupDir, "manual_backup.db")
	if err := db.Backup(ctx, backupFile); err != nil {
		t.Fatalf("Backup failed: %v", err)
	}

	if err := cfgRepo.Set(ctx, "unit_system", "MUTATED"); err != nil {
		t.Fatalf("Set mutated config failed: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close before restore failed: %v", err)
	}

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
	v3Bytes, err := migrations.FS.ReadFile("0003_seed_columns_length_variants.sql")
	if err != nil {
		t.Fatalf("read 0003_seed_columns_length_variants.sql failed: %v", err)
	}
	v4Bytes, err := migrations.FS.ReadFile("0004_imported_chromatograms.sql")
	if err != nil {
		t.Fatalf("read 0004_imported_chromatograms.sql failed: %v", err)
	}
	v5Bytes, err := migrations.FS.ReadFile("0005_peak_comparisons.sql")
	if err != nil {
		t.Fatalf("read 0005_peak_comparisons.sql failed: %v", err)
	}
	v6Bytes, err := migrations.FS.ReadFile("0006_instrument_runs.sql")
	if err != nil {
		t.Fatalf("read 0006_instrument_runs.sql failed: %v", err)
	}
	v7Bytes, err := migrations.FS.ReadFile("0007_run_results.sql")
	if err != nil {
		t.Fatalf("read 0007_run_results.sql failed: %v", err)
	}
	v8Bytes, err := migrations.FS.ReadFile("0008_diagnosis_cases.sql")
	if err != nil {
		t.Fatalf("read 0008_diagnosis_cases.sql failed: %v", err)
	}
	v9Bytes, err := migrations.FS.ReadFile("0009_reports.sql")
	if err != nil {
		t.Fatalf("read 0009_reports.sql failed: %v", err)
	}
	v10Bytes, err := migrations.FS.ReadFile("0010_teaching_progress.sql")
	if err != nil {
		t.Fatalf("read 0010_teaching_progress.sql failed: %v", err)
	}

	fsys := fstest.MapFS{
		"0001_init.sql":                         {Data: v1Bytes},
		"0002_column_library.sql":               {Data: v2Bytes},
		"0003_seed_columns_length_variants.sql": {Data: v3Bytes},
		"0004_imported_chromatograms.sql":       {Data: v4Bytes},
		"0005_peak_comparisons.sql":             {Data: v5Bytes},
		"0006_instrument_runs.sql":              {Data: v6Bytes},
		"0007_run_results.sql":                  {Data: v7Bytes},
		"0008_diagnosis_cases.sql":              {Data: v8Bytes},
		"0009_reports.sql":                      {Data: v9Bytes},
		"0010_teaching_progress.sql":            {Data: v10Bytes},
		"0011_add_marker.sql":                   {Data: []byte("INSERT OR IGNORE INTO system_config (key, value, updated_at) VALUES ('migrated_v11', 'true', '2026-11-30T00:00:00Z');")},
	}

	rep, err := db.MigrateFromFS(ctx, fsys, backupDir)
	if err != nil {
		t.Fatalf("upgrade MigrateFromFS failed: %v", err)
	}
	if len(rep.AppliedVersions) != 1 || rep.AppliedVersions[0] != 11 {
		t.Fatalf("expected version [11] applied, got %+v", rep)
	}
	if rep.BackupPath == "" {
		t.Fatalf("expected automatic pre-migration backup path")
	}
	if _, err := os.Stat(rep.BackupPath); err != nil {
		t.Fatalf("expected backup file to exist at %s: %v", rep.BackupPath, err)
	}
}
