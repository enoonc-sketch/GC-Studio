-- P5.1: Imported experimental chromatograms, raw samples, and detected peak analysis results.
-- Timestamps and numeric values are stored in raw units as imported (SI seconds for time_s).

CREATE TABLE IF NOT EXISTS imported_chromatograms (
    id           TEXT PRIMARY KEY,
    filename     TEXT NOT NULL,
    imported_at  TEXT NOT NULL,
    n_points     INTEGER NOT NULL CHECK (n_points >= 2),
    time_min_s   REAL NOT NULL,
    time_max_s   REAL NOT NULL CHECK (time_max_s > time_min_s),
    analyzed_at  TEXT
);

CREATE TABLE IF NOT EXISTS chromatogram_samples (
    chromatogram_id TEXT NOT NULL REFERENCES imported_chromatograms(id) ON DELETE CASCADE,
    seq             INTEGER NOT NULL CHECK (seq >= 0),
    t_s             REAL NOT NULL,
    response        REAL NOT NULL,
    PRIMARY KEY (chromatogram_id, seq)
);

CREATE INDEX IF NOT EXISTS idx_chromatogram_samples_chrom_id
    ON chromatogram_samples (chromatogram_id);

CREATE TABLE IF NOT EXISTS chromatogram_peaks (
    id                  TEXT PRIMARY KEY,
    chromatogram_id     TEXT NOT NULL REFERENCES imported_chromatograms(id) ON DELETE CASCADE,
    peak_index          INTEGER NOT NULL CHECK (peak_index >= 1),
    t_r_s               REAL NOT NULL,
    start_time_s        REAL NOT NULL,
    end_time_s          REAL NOT NULL,
    peak_height         REAL NOT NULL,
    peak_area           REAL NOT NULL,
    peak_width_half_s   REAL NOT NULL,
    asymmetry_factor_as REAL NOT NULL,
    overlapped          INTEGER NOT NULL CHECK (overlapped IN (0, 1)),
    noise_sigma         REAL NOT NULL,
    analyzed_at         TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_chromatogram_peaks_chrom_id
    ON chromatogram_peaks (chromatogram_id, peak_index);
