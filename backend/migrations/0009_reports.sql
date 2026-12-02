-- P9: Unified report center persistence.

CREATE TABLE IF NOT EXISTS reports (
    id           TEXT PRIMARY KEY,
    title        TEXT NOT NULL,
    kind         TEXT NOT NULL,
    source_json  TEXT NOT NULL,
    content_md   TEXT NOT NULL,
    content_html TEXT NOT NULL,
    created_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_reports_created_at
    ON reports (created_at DESC);