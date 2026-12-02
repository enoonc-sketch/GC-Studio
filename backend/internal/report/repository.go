package report

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Repository defines SQLite persistence for generated reports (isolated from source tables).
type Repository interface {
	CreateReport(ctx context.Context, rec ReportRecord) error
	GetReportByID(ctx context.Context, id string) (ReportRecord, error)
	ListReports(ctx context.Context, limit, offset int) ([]ReportSummary, error)
	DeleteReport(ctx context.Context, id string) error
}

type SQLiteRepository struct {
	db *sql.DB
}

func NewSQLiteRepository(db *sql.DB) *SQLiteRepository {
	return &SQLiteRepository{db: db}
}

func (r *SQLiteRepository) CreateReport(ctx context.Context, rec ReportRecord) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO reports (id, title, kind, source_json, content_md, content_html, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, rec.ID, rec.Title, rec.Kind, rec.SourceJSON, rec.ContentMD, rec.ContentHTML, rec.CreatedAt)
	return err
}

func (r *SQLiteRepository) GetReportByID(ctx context.Context, id string) (ReportRecord, error) {
	var rec ReportRecord
	err := r.db.QueryRowContext(ctx, `
		SELECT id, title, kind, source_json, content_md, content_html, created_at
		FROM reports
		WHERE id = ?
	`, strings.TrimSpace(id)).Scan(
		&rec.ID, &rec.Title, &rec.Kind, &rec.SourceJSON, &rec.ContentMD, &rec.ContentHTML, &rec.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ReportRecord{}, ErrNotFound
		}
		return ReportRecord{}, err
	}
	return rec, nil
}

func (r *SQLiteRepository) ListReports(ctx context.Context, limit, offset int) ([]ReportSummary, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, title, kind, created_at
		FROM reports
		ORDER BY created_at DESC, rowid DESC
		LIMIT ? OFFSET ?
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ReportSummary, 0)
	for rows.Next() {
		var item ReportSummary
		if err := rows.Scan(&item.ID, &item.Title, &item.Kind, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *SQLiteRepository) DeleteReport(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM reports WHERE id = ?`, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return ErrNotFound
	}
	return nil
}
