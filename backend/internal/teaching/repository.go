package teaching

import (
	"context"
	"database/sql"
)

// Repository defines local SQLite persistence for T1 teaching progress.
type Repository interface {
	RecordProgress(ctx context.Context, rec ProgressRecord) error
	ListLatestProgress(ctx context.Context) (map[string]ProgressRecord, error)
}

type SQLiteRepository struct {
	db *sql.DB
}

func NewSQLiteRepository(db *sql.DB) *SQLiteRepository {
	return &SQLiteRepository{db: db}
}

func (r *SQLiteRepository) RecordProgress(ctx context.Context, rec ProgressRecord) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO teaching_progress (id, lab_id, status, created_at)
		VALUES (?, ?, ?, ?)
	`, rec.ID, rec.LabID, rec.Status, rec.CreatedAt)
	return err
}

func (r *SQLiteRepository) ListLatestProgress(ctx context.Context) (map[string]ProgressRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, lab_id, status, created_at
		FROM teaching_progress
		ORDER BY created_at ASC, rowid ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	latest := make(map[string]ProgressRecord)
	for rows.Next() {
		var rec ProgressRecord
		if err := rows.Scan(&rec.ID, &rec.LabID, &rec.Status, &rec.CreatedAt); err != nil {
			return nil, err
		}
		latest[rec.LabID] = rec
	}
	return latest, rows.Err()
}
