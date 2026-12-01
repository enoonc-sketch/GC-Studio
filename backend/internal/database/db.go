package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/enoonc-sketch/GC-Studio/backend/migrations"
	_ "modernc.org/sqlite"
)

// DB wraps the SQLite handle and its file path.
type DB struct {
	sqlDB *sql.DB
	path  string
}

// MigrationFile represents a single versioned SQL migration.
type MigrationFile struct {
	Version  int
	Name     string
	SQL      string
	Checksum string
}

// MigrateReport summarizes the result of running migrations.
type MigrateReport struct {
	AppliedVersions []int
	BackupPath      string
}

// Open opens (or creates) a SQLite database at dbPath using pure-Go modernc.org/sqlite.
func Open(dbPath string) (*DB, error) {
	if strings.TrimSpace(dbPath) == "" {
		return nil, errors.New("database: path must not be empty")
	}
	if dbPath != ":memory:" {
		dir := filepath.Dir(dbPath)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create database dir %q: %w", dir, err)
			}
		}
	}

	sqlDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", dbPath, err)
	}
	// SQLite works best with a single writer connection to avoid SQLITE_BUSY under WAL.
	sqlDB.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA journal_mode = WAL;",
		"PRAGMA busy_timeout = 5000;",
	}
	for _, p := range pragmas {
		if _, err := sqlDB.Exec(p); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("apply pragma %q: %w", p, err)
		}
	}

	return &DB{sqlDB: sqlDB, path: dbPath}, nil
}

// SQLDB returns the underlying *sql.DB connection pool.
func (d *DB) SQLDB() *sql.DB {
	if d == nil {
		return nil
	}
	return d.sqlDB
}

// Close closes the underlying SQLite database.
func (d *DB) Close() error {
	if d == nil || d.sqlDB == nil {
		return nil
	}
	return d.sqlDB.Close()
}

// Path returns the configured database file path.
func (d *DB) Path() string {
	return d.path
}

// Migrate applies all embedded SQL migrations from backend/migrations.
func (d *DB) Migrate(ctx context.Context, backupDir string) (MigrateReport, error) {
	return d.MigrateFromFS(ctx, migrations.FS, backupDir)
}

// MigrateFromFS applies versioned SQL migrations from an fs.FS.
// If pending migrations exist and the database already has content on disk,
// an automatic backup is created in backupDir prior to applying upgrades.
func (d *DB) MigrateFromFS(ctx context.Context, fsys fs.FS, backupDir string) (MigrateReport, error) {
	var report MigrateReport

	if _, err := d.sqlDB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at TEXT NOT NULL,
			checksum TEXT NOT NULL
		);
	`); err != nil {
		return report, fmt.Errorf("ensure schema_migrations: %w", err)
	}

	files, err := loadMigrations(fsys)
	if err != nil {
		return report, err
	}

	applied, err := d.appliedVersions(ctx)
	if err != nil {
		return report, err
	}

	var pending []MigrationFile
	for _, m := range files {
		if existingChecksum, ok := applied[m.Version]; ok {
			if existingChecksum != m.Checksum {
				return report, fmt.Errorf("migration %d (%s) checksum mismatch: db=%s file=%s", m.Version, m.Name, existingChecksum, m.Checksum)
			}
			continue
		}
		pending = append(pending, m)
	}

	if len(pending) == 0 {
		return report, nil
	}

	// Automatically back up existing non-empty database before applying upgrades.
	if d.path != ":memory:" && backupDir != "" && len(applied) > 0 {
		ts := time.Now().UTC().Format("20060102T150405Z")
		backupPath := filepath.Join(backupDir, fmt.Sprintf("pre_migrate_v%d_%s.db", pending[0].Version, ts))
		if err := d.Backup(ctx, backupPath); err != nil {
			return report, fmt.Errorf("pre-migration backup failed: %w", err)
		}
		report.BackupPath = backupPath
	}

	for _, m := range pending {
		tx, err := d.sqlDB.BeginTx(ctx, nil)
		if err != nil {
			return report, fmt.Errorf("begin migration %d: %w", m.Version, err)
		}
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			_ = tx.Rollback()
			return report, fmt.Errorf("execute migration %d (%s): %w", m.Version, m.Name, err)
		}
		now := time.Now().UTC().Format(time.RFC3339)
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO schema_migrations (version, name, applied_at, checksum) VALUES (?, ?, ?, ?)`,
			m.Version, m.Name, now, m.Checksum,
		); err != nil {
			_ = tx.Rollback()
			return report, fmt.Errorf("record migration %d: %w", m.Version, err)
		}
		if err := tx.Commit(); err != nil {
			return report, fmt.Errorf("commit migration %d: %w", m.Version, err)
		}
		report.AppliedVersions = append(report.AppliedVersions, m.Version)
	}

	return report, nil
}

// Backup writes a consistent snapshot of the SQLite database to destPath using VACUUM INTO.
func (d *DB) Backup(ctx context.Context, destPath string) error {
	if strings.TrimSpace(destPath) == "" {
		return errors.New("database: backup destination path must not be empty")
	}
	dir := filepath.Dir(destPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create backup dir %q: %w", dir, err)
		}
	}
	// VACUUM INTO fails if destination file already exists.
	if err := os.Remove(destPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove existing backup file %q: %w", destPath, err)
	}
	if _, err := d.sqlDB.ExecContext(ctx, `VACUUM INTO ?`, destPath); err != nil {
		return fmt.Errorf("vacuum into %q: %w", destPath, err)
	}
	return nil
}

// RestoreFile restores a backup file to targetDBPath. The caller must close any open DB handle first.
func RestoreFile(backupPath, targetDBPath string) error {
	info, err := os.Stat(backupPath)
	if err != nil {
		return fmt.Errorf("stat backup %q: %w", backupPath, err)
	}
	if info.Size() == 0 {
		return fmt.Errorf("backup file %q is empty", backupPath)
	}

	dir := filepath.Dir(targetDBPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create target dir %q: %w", dir, err)
		}
	}

	// Remove stale WAL/SHM sidecar files before replacing the main DB file.
	for _, suffix := range []string{"-wal", "-shm"} {
		_ = os.Remove(targetDBPath + suffix)
	}

	src, err := os.Open(backupPath)
	if err != nil {
		return fmt.Errorf("open backup %q: %w", backupPath, err)
	}
	defer src.Close()

	tmpPath := targetDBPath + ".restore.tmp"
	dst, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("create temp restore file: %w", err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("copy backup data: %w", err)
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("sync restored file: %w", err)
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close restored file: %w", err)
	}
	if err := os.Rename(tmpPath, targetDBPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace database file: %w", err)
	}
	return nil
}

// EnsureDefaultConfig seeds missing keys in system_config without overwriting existing values.
func (d *DB) EnsureDefaultConfig(ctx context.Context, defaults map[string]string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	for k, v := range defaults {
		if _, err := d.sqlDB.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO system_config (key, value, updated_at) VALUES (?, ?, ?)`,
			k, v, now,
		); err != nil {
			return fmt.Errorf("seed system_config key %q: %w", k, err)
		}
	}
	return nil
}

func (d *DB) appliedVersions(ctx context.Context) (map[int]string, error) {
	rows, err := d.sqlDB.QueryContext(ctx, `SELECT version, checksum FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("query schema_migrations: %w", err)
	}
	defer rows.Close()

	out := make(map[int]string)
	for rows.Next() {
		var v int
		var cs string
		if err := rows.Scan(&v, &cs); err != nil {
			return nil, fmt.Errorf("scan schema_migrations: %w", err)
		}
		out[v] = cs
	}
	return out, rows.Err()
}

func loadMigrations(fsys fs.FS) ([]MigrationFile, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations fs: %w", err)
	}

	var list []MigrationFile
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		parts := strings.SplitN(entry.Name(), "_", 2)
		if len(parts) < 2 {
			return nil, fmt.Errorf("invalid migration filename %q: expected NNNN_name.sql", entry.Name())
		}
		ver, err := strconv.Atoi(parts[0])
		if err != nil || ver <= 0 {
			return nil, fmt.Errorf("invalid migration version in %q", entry.Name())
		}
		raw, err := fs.ReadFile(fsys, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", entry.Name(), err)
		}
		sum := sha256.Sum256(raw)
		list = append(list, MigrationFile{
			Version:  ver,
			Name:     entry.Name(),
			SQL:      string(raw),
			Checksum: hex.EncodeToString(sum[:]),
		})
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].Version < list[j].Version
	})
	return list, nil
}
