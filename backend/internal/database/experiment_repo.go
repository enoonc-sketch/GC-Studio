package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/experiment"
)

// ExperimentRepo implements experiment.Repository on SQLite.
type ExperimentRepo struct {
	db *DB
}

// NewExperimentRepo creates an ExperimentRepo backed by db.
func NewExperimentRepo(db *DB) *ExperimentRepo {
	return &ExperimentRepo{db: db}
}

func (r *ExperimentRepo) Create(ctx context.Context, exp experiment.Experiment) error {
	_, err := r.db.sqlDB.ExecContext(
		ctx,
		`INSERT INTO experiments (id, name, description, model_id, model_version, params_snapshot, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		exp.ID,
		exp.Name,
		exp.Description,
		exp.ModelID,
		exp.ModelVersion,
		string(exp.ParamsSnapshot),
		exp.CreatedAt,
		exp.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert experiment %q: %w", exp.ID, err)
	}
	return nil
}

func (r *ExperimentRepo) GetByID(ctx context.Context, id string) (experiment.Experiment, error) {
	var exp experiment.Experiment
	var snapshot string
	err := r.db.sqlDB.QueryRowContext(
		ctx,
		`SELECT id, name, description, model_id, model_version, params_snapshot, created_at, updated_at
		 FROM experiments WHERE id = ?`,
		id,
	).Scan(
		&exp.ID,
		&exp.Name,
		&exp.Description,
		&exp.ModelID,
		&exp.ModelVersion,
		&snapshot,
		&exp.CreatedAt,
		&exp.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return experiment.Experiment{}, experiment.ErrNotFound
	}
	if err != nil {
		return experiment.Experiment{}, fmt.Errorf("query experiment %q: %w", id, err)
	}
	exp.ParamsSnapshot = json.RawMessage(snapshot)
	return exp, nil
}

func (r *ExperimentRepo) List(ctx context.Context, limit, offset int) ([]experiment.Experiment, error) {
	rows, err := r.db.sqlDB.QueryContext(
		ctx,
		`SELECT id, name, description, model_id, model_version, params_snapshot, created_at, updated_at
		 FROM experiments ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`,
		limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("list experiments: %w", err)
	}
	defer rows.Close()

	out := make([]experiment.Experiment, 0)
	for rows.Next() {
		var exp experiment.Experiment
		var snapshot string
		if err := rows.Scan(
			&exp.ID,
			&exp.Name,
			&exp.Description,
			&exp.ModelID,
			&exp.ModelVersion,
			&snapshot,
			&exp.CreatedAt,
			&exp.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan experiment: %w", err)
		}
		exp.ParamsSnapshot = json.RawMessage(snapshot)
		out = append(out, exp)
	}
	return out, rows.Err()
}
