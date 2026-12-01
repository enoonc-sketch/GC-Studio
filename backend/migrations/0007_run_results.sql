-- P6.4: Persisted full chromatogram and trajectory results for completed (READY) runs.

CREATE TABLE IF NOT EXISTS run_results (
    run_id      TEXT PRIMARY KEY REFERENCES instrument_runs(id) ON DELETE CASCADE,
    result_json TEXT NOT NULL,
    created_at  TEXT NOT NULL
);
