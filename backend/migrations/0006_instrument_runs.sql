-- P6.1: Virtual GC instrument configuration, run lifecycle records, and state transition events.

CREATE TABLE IF NOT EXISTS instruments (
    id          TEXT PRIMARY KEY,
    config_json TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS instrument_runs (
    id                 TEXT PRIMARY KEY,
    instrument_id      TEXT NOT NULL REFERENCES instruments(id) ON DELETE CASCADE,
    status             TEXT NOT NULL CHECK (status IN ('IDLE', 'READY', 'INJECT', 'RUNNING', 'COOLING', 'ABORTED')),
    temp_program_json  TEXT NOT NULL,
    metrics_json       TEXT NOT NULL,
    peaks_summary_json TEXT NOT NULL,
    created_at         TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_instrument_runs_created
    ON instrument_runs (created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_instrument_runs_inst_id
    ON instrument_runs (instrument_id, created_at DESC);

CREATE TABLE IF NOT EXISTS run_events (
    id          TEXT PRIMARY KEY,
    run_id      TEXT NOT NULL REFERENCES instrument_runs(id) ON DELETE CASCADE,
    seq         INTEGER NOT NULL CHECK (seq >= 1),
    sim_time_s  REAL NOT NULL,
    recorded_at TEXT NOT NULL,
    event       TEXT NOT NULL,
    detail      TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_run_events_run_seq
    ON run_events (run_id, seq ASC);
