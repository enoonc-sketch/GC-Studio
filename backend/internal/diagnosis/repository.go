package diagnosis

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Repository abstracts read access to the diagnosis seed case library.
type Repository interface {
	ListCases(ctx context.Context) ([]DiagnosisCase, error)
	GetCaseByID(ctx context.Context, id string) (DiagnosisCase, error)
}

type SQLiteRepository struct {
	db *sql.DB
}

func NewSQLiteRepository(db *sql.DB) *SQLiteRepository {
	return &SQLiteRepository{db: db}
}

func (r *SQLiteRepository) ListCases(ctx context.Context) ([]DiagnosisCase, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, title, fault_code, description, symptom_json, expected_severity, created_at
		FROM diagnosis_cases
		ORDER BY fault_code ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}

	out := make([]DiagnosisCase, 0)
	for rows.Next() {
		var c DiagnosisCase
		if err := rows.Scan(&c.ID, &c.Title, &c.FaultCode, &c.Description, &c.SymptomJSON, &c.ExpectedSeverity, &c.CreatedAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	// Close outer rows before loading child check items to avoid single-connection deadlock.
	if err := rows.Close(); err != nil {
		return nil, err
	}

	for i := range out {
		checks, err := r.loadChecks(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Checks = checks
	}
	return out, nil
}

func (r *SQLiteRepository) GetCaseByID(ctx context.Context, id string) (DiagnosisCase, error) {
	var c DiagnosisCase
	err := r.db.QueryRowContext(ctx, `
		SELECT id, title, fault_code, description, symptom_json, expected_severity, created_at
		FROM diagnosis_cases
		WHERE id = ?
	`, strings.TrimSpace(id)).Scan(&c.ID, &c.Title, &c.FaultCode, &c.Description, &c.SymptomJSON, &c.ExpectedSeverity, &c.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DiagnosisCase{}, ErrNotFound
		}
		return DiagnosisCase{}, err
	}
	checks, err := r.loadChecks(ctx, c.ID)
	if err != nil {
		return DiagnosisCase{}, err
	}
	c.Checks = checks
	return c, nil
}

func (r *SQLiteRepository) loadChecks(ctx context.Context, caseID string) ([]DiagnosisCaseCheck, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, case_id, check_text, sort_order
		FROM diagnosis_case_checks
		WHERE case_id = ?
		ORDER BY sort_order ASC, id ASC
	`, caseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	checks := make([]DiagnosisCaseCheck, 0)
	for rows.Next() {
		var ch DiagnosisCaseCheck
		if err := rows.Scan(&ch.ID, &ch.CaseID, &ch.CheckText, &ch.SortOrder); err != nil {
			return nil, err
		}
		checks = append(checks, ch)
	}
	return checks, rows.Err()
}
