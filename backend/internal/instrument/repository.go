package instrument

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Repository defines SQLite persistence for virtual instrument configs and run records.
type Repository interface {
	UpsertInstrument(ctx context.Context, cfg VirtualInstrumentConfig, now string) error
	GetInstrument(ctx context.Context, id string) (VirtualInstrumentConfig, error)
	SaveRun(ctx context.Context, run RunRecord) error
	GetRunByID(ctx context.Context, runID string) (RunRecord, error)
	ListRuns(ctx context.Context, limit, offset int) ([]RunRecord, error)
	AbortRun(ctx context.Context, runID string, event RunEvent) (RunRecord, error)
}

type SQLiteRepository struct {
	db *sql.DB
}

func NewSQLiteRepository(db *sql.DB) *SQLiteRepository {
	return &SQLiteRepository{db: db}
}

func (r *SQLiteRepository) UpsertInstrument(ctx context.Context, cfg VirtualInstrumentConfig, now string) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO instruments (id, config_json, created_at, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET config_json = excluded.config_json, updated_at = excluded.updated_at
	`, cfg.ID, string(raw), now, now)
	return err
}

func (r *SQLiteRepository) GetInstrument(ctx context.Context, id string) (VirtualInstrumentConfig, error) {
	var raw string
	err := r.db.QueryRowContext(ctx, `SELECT config_json FROM instruments WHERE id = ?`, strings.TrimSpace(id)).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return VirtualInstrumentConfig{}, ErrNotFound
		}
		return VirtualInstrumentConfig{}, err
	}
	var cfg VirtualInstrumentConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return VirtualInstrumentConfig{}, err
	}
	return cfg, nil
}

func (r *SQLiteRepository) SaveRun(ctx context.Context, run RunRecord) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	tpJSON, err := json.Marshal(run.TempProgram)
	if err != nil {
		return err
	}
	metJSON, err := json.Marshal(run.Metrics)
	if err != nil {
		return err
	}
	pkJSON, err := json.Marshal(run.PeaksSummary)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO instrument_runs (id, instrument_id, status, temp_program_json, metrics_json, peaks_summary_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, run.ID, run.InstrumentID, run.Status, string(tpJSON), string(metJSON), string(pkJSON), run.CreatedAt)
	if err != nil {
		return err
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO run_events (id, run_id, seq, sim_time_s, recorded_at, event, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, ev := range run.Events {
		evID := fmt.Sprintf("%s-ev-%03d", run.ID, ev.Seq)
		if _, err = stmt.ExecContext(ctx, evID, run.ID, ev.Seq, ev.SimTimeS, ev.RecordedAt, ev.Event, ev.Detail); err != nil {
			return err
		}
	}

	err = tx.Commit()
	return err
}

func (r *SQLiteRepository) GetRunByID(ctx context.Context, runID string) (RunRecord, error) {
	var run RunRecord
	var tpJSON, metJSON, pkJSON string
	err := r.db.QueryRowContext(ctx, `
		SELECT id, instrument_id, status, temp_program_json, metrics_json, peaks_summary_json, created_at
		FROM instrument_runs
		WHERE id = ?
	`, strings.TrimSpace(runID)).Scan(
		&run.ID, &run.InstrumentID, &run.Status, &tpJSON, &metJSON, &pkJSON, &run.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return RunRecord{}, ErrNotFound
		}
		return RunRecord{}, err
	}
	if err := json.Unmarshal([]byte(tpJSON), &run.TempProgram); err != nil {
		return RunRecord{}, err
	}
	if err := json.Unmarshal([]byte(metJSON), &run.Metrics); err != nil {
		return RunRecord{}, err
	}
	if err := json.Unmarshal([]byte(pkJSON), &run.PeaksSummary); err != nil {
		return RunRecord{}, err
	}
	events, err := r.loadEvents(ctx, run.ID)
	if err != nil {
		return RunRecord{}, err
	}
	run.Events = events
	return run, nil
}

func (r *SQLiteRepository) ListRuns(ctx context.Context, limit, offset int) ([]RunRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, instrument_id, status, temp_program_json, metrics_json, peaks_summary_json, created_at
		FROM instrument_runs
		ORDER BY created_at DESC, rowid DESC
		LIMIT ? OFFSET ?
	`, limit, offset)
	if err != nil {
		return nil, err
	}

	type rawRun struct {
		run     RunRecord
		tpJSON  string
		metJSON string
		pkJSON  string
	}
	var rawList []rawRun
	for rows.Next() {
		var rr rawRun
		if err := rows.Scan(
			&rr.run.ID, &rr.run.InstrumentID, &rr.run.Status,
			&rr.tpJSON, &rr.metJSON, &rr.pkJSON, &rr.run.CreatedAt,
		); err != nil {
			_ = rows.Close()
			return nil, err
		}
		rawList = append(rawList, rr)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	// Close outer rows before loading child events to avoid single-connection deadlock.
	if err := rows.Close(); err != nil {
		return nil, err
	}

	out := make([]RunRecord, 0, len(rawList))
	for _, rr := range rawList {
		if err := json.Unmarshal([]byte(rr.tpJSON), &rr.run.TempProgram); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(rr.metJSON), &rr.run.Metrics); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(rr.pkJSON), &rr.run.PeaksSummary); err != nil {
			return nil, err
		}
		events, err := r.loadEvents(ctx, rr.run.ID)
		if err != nil {
			return nil, err
		}
		rr.run.Events = events
		out = append(out, rr.run)
	}
	return out, nil
}

func (r *SQLiteRepository) AbortRun(ctx context.Context, runID string, event RunEvent) (RunRecord, error) {
	existing, err := r.GetRunByID(ctx, runID)
	if err != nil {
		return RunRecord{}, err
	}
	// Idempotent abort: if already completed (READY) or ABORTED, return current state without error.
	if existing.Status == StateAborted || existing.Status == StateReady {
		return existing, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return RunRecord{}, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if _, err = tx.ExecContext(ctx, `UPDATE instrument_runs SET status = ? WHERE id = ?`, StateAborted, existing.ID); err != nil {
		return RunRecord{}, err
	}
	nextSeq := len(existing.Events) + 1
	evID := fmt.Sprintf("%s-ev-%03d", existing.ID, nextSeq)
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO run_events (id, run_id, seq, sim_time_s, recorded_at, event, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, evID, existing.ID, nextSeq, event.SimTimeS, event.RecordedAt, event.Event, event.Detail); err != nil {
		return RunRecord{}, err
	}

	if err = tx.Commit(); err != nil {
		return RunRecord{}, err
	}
	return r.GetRunByID(ctx, existing.ID)
}

func (r *SQLiteRepository) loadEvents(ctx context.Context, runID string) ([]RunEvent, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT seq, sim_time_s, recorded_at, event, detail
		FROM run_events
		WHERE run_id = ?
		ORDER BY seq ASC
	`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]RunEvent, 0)
	for rows.Next() {
		var ev RunEvent
		if err := rows.Scan(&ev.Seq, &ev.SimTimeS, &ev.RecordedAt, &ev.Event, &ev.Detail); err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	return events, rows.Err()
}
