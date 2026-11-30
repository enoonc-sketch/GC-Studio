package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrConfigNotFound is returned when a system_config key does not exist.
var ErrConfigNotFound = errors.New("system config key not found")

// ConfigRepo provides repository access to system_config.
type ConfigRepo struct {
	db *DB
}

// NewConfigRepo creates a ConfigRepo backed by db.
func NewConfigRepo(db *DB) *ConfigRepo {
	return &ConfigRepo{db: db}
}

// Get retrieves the value for key from system_config.
func (r *ConfigRepo) Get(ctx context.Context, key string) (string, error) {
	var val string
	err := r.db.sqlDB.QueryRowContext(ctx, `SELECT value FROM system_config WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrConfigNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get system_config %q: %w", key, err)
	}
	return val, nil
}

// Set upserts a key-value entry in system_config.
func (r *ConfigRepo) Set(ctx context.Context, key, value string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.sqlDB.ExecContext(
		ctx,
		`INSERT INTO system_config (key, value, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, now,
	)
	if err != nil {
		return fmt.Errorf("set system_config %q: %w", key, err)
	}
	return nil
}

// List returns all key-value pairs in system_config.
func (r *ConfigRepo) List(ctx context.Context) (map[string]string, error) {
	rows, err := r.db.sqlDB.QueryContext(ctx, `SELECT key, value FROM system_config ORDER BY key ASC`)
	if err != nil {
		return nil, fmt.Errorf("list system_config: %w", err)
	}
	defer rows.Close()

	res := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("scan system_config: %w", err)
		}
		res[k] = v
	}
	return res, rows.Err()
}
