package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrSimulationRunNotFound is returned when a simulation_runs row does not exist.
var ErrSimulationRunNotFound = errors.New("simulation run not found")

// SimulationRun represents a persisted simulation execution record.
type SimulationRun struct {
	ID             string `json:"id"`
	ExperimentID   string `json:"experiment_id"`
	Status         string `json:"status"`
	ModelID        string `json:"model_id"`
	ModelVersion   string `json:"model_version"`
	EngineVersion  string `json:"engine_version"`
	Seed           int64  `json:"seed"`
	InputSnapshot  string `json:"input_snapshot"`
	ResultSummary  string `json:"result_summary,omitempty"`
	ResultChecksum string `json:"result_checksum,omitempty"`
	ErrorCode      string `json:"error_code,omitempty"`
	ErrorMessage   string `json:"error_message,omitempty"`
	CreatedAt      string `json:"created_at"`
	CompletedAt    string `json:"completed_at,omitempty"`
}

// SimulationRunRepo provides repository access to simulation_runs.
type SimulationRunRepo struct {
	db *DB
}

// NewSimulationRunRepo creates a SimulationRunRepo backed by db.
func NewSimulationRunRepo(db *DB) *SimulationRunRepo {
	return &SimulationRunRepo{db: db}
}

func (r *SimulationRunRepo) Create(ctx context.Context, run SimulationRun) error {
	_, err := r.db.sqlDB.ExecContext(
		ctx,
		`INSERT INTO simulation_runs (
			id, experiment_id, status, model_id, model_version, engine_version,
			seed, input_snapshot, result_summary, result_checksum,
			error_code, error_message, created_at, completed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.ExperimentID, run.Status, run.ModelID, run.ModelVersion, run.EngineVersion,
		run.Seed, run.InputSnapshot, nullIfEmpty(run.ResultSummary), nullIfEmpty(run.ResultChecksum),
		nullIfEmpty(run.ErrorCode), nullIfEmpty(run.ErrorMessage), run.CreatedAt, nullIfEmpty(run.CompletedAt),
	)
	if err != nil {
		return fmt.Errorf("insert simulation_run %q: %w", run.ID, err)
	}
	return nil
}

// UpdateStatus updates the lifecycle state and outcome fields of an existing simulation run.
func (r *SimulationRunRepo) UpdateStatus(ctx context.Context, run SimulationRun) error {
	res, err := r.db.sqlDB.ExecContext(
		ctx,
		`UPDATE simulation_runs
		 SET status = ?, engine_version = ?, result_summary = ?, result_checksum = ?,
		     error_code = ?, error_message = ?, completed_at = ?
		 WHERE id = ?`,
		run.Status,
		run.EngineVersion,
		nullIfEmpty(run.ResultSummary),
		nullIfEmpty(run.ResultChecksum),
		nullIfEmpty(run.ErrorCode),
		nullIfEmpty(run.ErrorMessage),
		nullIfEmpty(run.CompletedAt),
		run.ID,
	)
	if err != nil {
		return fmt.Errorf("update simulation_run %q: %w", run.ID, err)
	}
	affected, err := res.RowsAffected()
	if err == nil && affected == 0 {
		return ErrSimulationRunNotFound
	}
	return nil
}

func (r *SimulationRunRepo) GetByID(ctx context.Context, id string) (SimulationRun, error) {
	var run SimulationRun
	var summary, checksum, errCode, errMsg, completed sql.NullString
	err := r.db.sqlDB.QueryRowContext(
		ctx,
		`SELECT id, experiment_id, status, model_id, model_version, engine_version,
		        seed, input_snapshot, result_summary, result_checksum,
		        error_code, error_message, created_at, completed_at
		 FROM simulation_runs WHERE id = ?`,
		id,
	).Scan(
		&run.ID, &run.ExperimentID, &run.Status, &run.ModelID, &run.ModelVersion, &run.EngineVersion,
		&run.Seed, &run.InputSnapshot, &summary, &checksum, &errCode, &errMsg, &run.CreatedAt, &completed,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SimulationRun{}, ErrSimulationRunNotFound
	}
	if err != nil {
		return SimulationRun{}, fmt.Errorf("query simulation_run %q: %w", id, err)
	}
	run.ResultSummary = summary.String
	run.ResultChecksum = checksum.String
	run.ErrorCode = errCode.String
	run.ErrorMessage = errMsg.String
	run.CompletedAt = completed.String
	return run, nil
}

// ListByExperimentID returns all runs associated with an experiment, newest first.
func (r *SimulationRunRepo) ListByExperimentID(ctx context.Context, experimentID string) ([]SimulationRun, error) {
	rows, err := r.db.sqlDB.QueryContext(
		ctx,
		`SELECT id, experiment_id, status, model_id, model_version, engine_version,
		        seed, input_snapshot, result_summary, result_checksum,
		        error_code, error_message, created_at, completed_at
		 FROM simulation_runs WHERE experiment_id = ? ORDER BY created_at DESC, id DESC`,
		experimentID,
	)
	if err != nil {
		return nil, fmt.Errorf("list simulation_runs for %q: %w", experimentID, err)
	}
	defer rows.Close()

	out := make([]SimulationRun, 0)
	for rows.Next() {
		var run SimulationRun
		var summary, checksum, errCode, errMsg, completed sql.NullString
		if err := rows.Scan(
			&run.ID, &run.ExperimentID, &run.Status, &run.ModelID, &run.ModelVersion, &run.EngineVersion,
			&run.Seed, &run.InputSnapshot, &summary, &checksum, &errCode, &errMsg, &run.CreatedAt, &completed,
		); err != nil {
			return nil, fmt.Errorf("scan simulation_run: %w", err)
		}
		run.ResultSummary = summary.String
		run.ResultChecksum = checksum.String
		run.ErrorCode = errCode.String
		run.ErrorMessage = errMsg.String
		run.CompletedAt = completed.String
		out = append(out, run)
	}
	return out, rows.Err()
}

func nullIfEmpty(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}
