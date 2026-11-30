-- P5.2: Peak comparison runs and per-peak match/delta records between simulated and measured peaks.

CREATE TABLE IF NOT EXISTS peak_comparisons (
    id                  TEXT PRIMARY KEY,
    chromatogram_id     TEXT NOT NULL REFERENCES imported_chromatograms(id) ON DELETE CASCADE,
    created_at          TEXT NOT NULL,
    tolerance_s         REAL NOT NULL CHECK (tolerance_s > 0),
    n_measured          INTEGER NOT NULL CHECK (n_measured >= 0),
    n_simulated         INTEGER NOT NULL CHECK (n_simulated >= 0),
    n_matched           INTEGER NOT NULL CHECK (n_matched >= 0),
    n_missing           INTEGER NOT NULL CHECK (n_missing >= 0),
    n_extra             INTEGER NOT NULL CHECK (n_extra >= 0),
    mean_abs_dtr_pct    REAL NOT NULL,
    max_abs_dtr_pct     REAL NOT NULL,
    mean_abs_darea_pct  REAL NOT NULL,
    note                TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_peak_comparisons_chrom_created
    ON peak_comparisons (chromatogram_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS comparison_matches (
    id                  TEXT PRIMARY KEY,
    comparison_id       TEXT NOT NULL REFERENCES peak_comparisons(id) ON DELETE CASCADE,
    match_order         INTEGER NOT NULL CHECK (match_order >= 1),
    status              TEXT NOT NULL CHECK (status IN ('matched', 'missing', 'extra')),
    measured_peak_id    TEXT,
    simulated_component TEXT,
    measured_tr_s       REAL,
    simulated_tr_s      REAL,
    measured_height     REAL,
    simulated_height    REAL,
    measured_area       REAL,
    simulated_area      REAL,
    measured_wh_s       REAL,
    simulated_wh_s      REAL,
    dtr_s               REAL,
    dtr_pct             REAL,
    darea_pct           REAL,
    dheight_pct         REAL,
    dwh_pct             REAL
);

CREATE INDEX IF NOT EXISTS idx_comparison_matches_comp_id
    ON comparison_matches (comparison_id, match_order);
