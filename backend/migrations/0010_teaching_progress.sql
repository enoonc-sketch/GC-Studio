-- T1: Local SQLite persistence for guided teaching lab progress.

CREATE TABLE IF NOT EXISTS teaching_progress (
    id         TEXT PRIMARY KEY,
    lab_id     TEXT NOT NULL,
    status     TEXT NOT NULL CHECK (status IN ('started', 'completed')),
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_teaching_progress_lab_created
    ON teaching_progress (lab_id, created_at DESC);
