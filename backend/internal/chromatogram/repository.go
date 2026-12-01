package chromatogram

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Repository defines SQLite persistence operations for imported chromatograms, peaks, and comparisons.
type Repository interface {
	InsertChromatogramWithSamples(ctx context.Context, meta ChromatogramMeta, samples []SamplePoint) error
	GetMetaByID(ctx context.Context, id string) (ChromatogramMeta, error)
	GetDetailByID(ctx context.Context, id string, maxRows int) (ChromatogramDetail, error)
	GetAllSamples(ctx context.Context, id string) ([]SamplePoint, error)
	ListMetas(ctx context.Context, limit, offset int) ([]ChromatogramMeta, error)
	SavePeaks(ctx context.Context, chromatogramID string, analyzedAt string, peaks []PeakRecord) error
	GetPeaksByChromatogramID(ctx context.Context, chromatogramID string) ([]PeakRecord, error)
	SaveComparison(ctx context.Context, comp PeakComparisonResult) error
	GetComparisonByID(ctx context.Context, comparisonID string) (PeakComparisonResult, error)
	ListComparisonsByChromatogramID(ctx context.Context, chromatogramID string) ([]PeakComparisonResult, error)
}

type SQLiteRepository struct {
	db *sql.DB
}

func NewSQLiteRepository(db *sql.DB) *SQLiteRepository {
	return &SQLiteRepository{db: db}
}

func (r *SQLiteRepository) InsertChromatogramWithSamples(ctx context.Context, meta ChromatogramMeta, samples []SamplePoint) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction failed: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO imported_chromatograms (id, filename, imported_at, n_points, time_min_s, time_max_s, analyzed_at)
		VALUES (?, ?, ?, ?, ?, ?, NULL)
	`, meta.ID, meta.Filename, meta.ImportedAt, meta.NPoints, meta.TimeMinS, meta.TimeMaxS)
	if err != nil {
		return fmt.Errorf("insert imported_chromatograms failed: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO chromatogram_samples (chromatogram_id, seq, t_s, response)
		VALUES (?, ?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("prepare chromatogram_samples insert failed: %w", err)
	}
	defer stmt.Close()

	for _, pt := range samples {
		if _, err = stmt.ExecContext(ctx, meta.ID, pt.Seq, pt.TS, pt.Response); err != nil {
			return fmt.Errorf("insert chromatogram_samples seq %d failed: %w", pt.Seq, err)
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction failed: %w", err)
	}
	return nil
}

func (r *SQLiteRepository) GetMetaByID(ctx context.Context, id string) (ChromatogramMeta, error) {
	var m ChromatogramMeta
	var analyzedAt sql.NullString
	err := r.db.QueryRowContext(ctx, `
		SELECT id, filename, imported_at, n_points, time_min_s, time_max_s, analyzed_at
		FROM imported_chromatograms
		WHERE id = ?
	`, strings.TrimSpace(id)).Scan(&m.ID, &m.Filename, &m.ImportedAt, &m.NPoints, &m.TimeMinS, &m.TimeMaxS, &analyzedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ChromatogramMeta{}, ErrNotFound
		}
		return ChromatogramMeta{}, err
	}
	if analyzedAt.Valid {
		v := analyzedAt.String
		m.AnalyzedAt = &v
	}
	return m, nil
}

func (r *SQLiteRepository) GetDetailByID(ctx context.Context, id string, maxRows int) (ChromatogramDetail, error) {
	meta, err := r.GetMetaByID(ctx, id)
	if err != nil {
		return ChromatogramDetail{}, err
	}

	detail := ChromatogramDetail{
		ChromatogramMeta: meta,
		Samples:          []SamplePoint{},
	}

	if meta.NPoints > maxRows {
		detail.SamplesTruncated = true
		detail.TruncationNotice = fmt.Sprintf(
			"采样点数（%d）超过单次详情返回上限（%d 行）；本批已仅返回元数据，分页查询将在后续批次支持。",
			meta.NPoints,
			maxRows,
		)
		return detail, nil
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT seq, t_s, response
		FROM chromatogram_samples
		WHERE chromatogram_id = ?
		ORDER BY seq ASC
	`, meta.ID)
	if err != nil {
		return ChromatogramDetail{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var pt SamplePoint
		if err := rows.Scan(&pt.Seq, &pt.TS, &pt.Response); err != nil {
			return ChromatogramDetail{}, err
		}
		detail.Samples = append(detail.Samples, pt)
	}
	if err := rows.Err(); err != nil {
		return ChromatogramDetail{}, err
	}
	return detail, nil
}

func (r *SQLiteRepository) GetAllSamples(ctx context.Context, id string) ([]SamplePoint, error) {
	if _, err := r.GetMetaByID(ctx, id); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT seq, t_s, response
		FROM chromatogram_samples
		WHERE chromatogram_id = ?
		ORDER BY seq ASC
	`, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pts []SamplePoint
	for rows.Next() {
		var pt SamplePoint
		if err := rows.Scan(&pt.Seq, &pt.TS, &pt.Response); err != nil {
			return nil, err
		}
		pts = append(pts, pt)
	}
	return pts, rows.Err()
}

func (r *SQLiteRepository) ListMetas(ctx context.Context, limit, offset int) ([]ChromatogramMeta, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, filename, imported_at, n_points, time_min_s, time_max_s, analyzed_at
		FROM imported_chromatograms
		ORDER BY imported_at DESC, id DESC
		LIMIT ? OFFSET ?
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ChromatogramMeta, 0)
	for rows.Next() {
		var m ChromatogramMeta
		var analyzedAt sql.NullString
		if err := rows.Scan(&m.ID, &m.Filename, &m.ImportedAt, &m.NPoints, &m.TimeMinS, &m.TimeMaxS, &analyzedAt); err != nil {
			return nil, err
		}
		if analyzedAt.Valid {
			v := analyzedAt.String
			m.AnalyzedAt = &v
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (r *SQLiteRepository) SavePeaks(ctx context.Context, chromatogramID string, analyzedAt string, peaks []PeakRecord) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if _, err = tx.ExecContext(ctx, `DELETE FROM chromatogram_peaks WHERE chromatogram_id = ?`, chromatogramID); err != nil {
		return err
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO chromatogram_peaks (
			id, chromatogram_id, peak_index, t_r_s, start_time_s, end_time_s,
			peak_height, peak_area, peak_width_half_s, asymmetry_factor_as,
			overlapped, noise_sigma, analyzed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, pk := range peaks {
		ov := 0
		if pk.Overlapped {
			ov = 1
		}
		if _, err = stmt.ExecContext(
			ctx,
			pk.ID, pk.ChromatogramID, pk.PeakIndex, pk.TRs, pk.StartTimeS, pk.EndTimeS,
			pk.PeakHeight, pk.PeakArea, pk.PeakWidthHalfS, pk.AsymmetryFactorAs,
			ov, pk.NoiseSigma, pk.AnalyzedAt,
		); err != nil {
			return err
		}
	}

	if _, err = tx.ExecContext(ctx, `UPDATE imported_chromatograms SET analyzed_at = ? WHERE id = ?`, analyzedAt, chromatogramID); err != nil {
		return err
	}

	err = tx.Commit()
	return err
}

func (r *SQLiteRepository) GetPeaksByChromatogramID(ctx context.Context, chromatogramID string) ([]PeakRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, chromatogram_id, peak_index, t_r_s, start_time_s, end_time_s,
		       peak_height, peak_area, peak_width_half_s, asymmetry_factor_as,
		       overlapped, noise_sigma, analyzed_at
		FROM chromatogram_peaks
		WHERE chromatogram_id = ?
		ORDER BY peak_index ASC
	`, strings.TrimSpace(chromatogramID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var peaks []PeakRecord
	for rows.Next() {
		var pk PeakRecord
		var ov int
		if err := rows.Scan(
			&pk.ID, &pk.ChromatogramID, &pk.PeakIndex, &pk.TRs, &pk.StartTimeS, &pk.EndTimeS,
			&pk.PeakHeight, &pk.PeakArea, &pk.PeakWidthHalfS, &pk.AsymmetryFactorAs,
			&ov, &pk.NoiseSigma, &pk.AnalyzedAt,
		); err != nil {
			return nil, err
		}
		pk.Overlapped = ov != 0
		peaks = append(peaks, pk)
	}
	return peaks, rows.Err()
}

func (r *SQLiteRepository) SaveComparison(ctx context.Context, comp PeakComparisonResult) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO peak_comparisons (
			id, chromatogram_id, created_at, tolerance_s,
			n_measured, n_simulated, n_matched, n_missing, n_extra,
			mean_abs_dtr_pct, max_abs_dtr_pct, mean_abs_darea_pct, note
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		comp.ID, comp.ChromatogramID, comp.CreatedAt, comp.ToleranceS,
		comp.NMeasured, comp.NSimulated, comp.NMatched, comp.NMissing, comp.NExtra,
		comp.MeanAbsDtRPct, comp.MaxAbsDtRPct, comp.MeanAbsDAreaPct, comp.Note,
	)
	if err != nil {
		return err
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO comparison_matches (
			id, comparison_id, match_order, status,
			measured_peak_id, simulated_component,
			measured_tr_s, simulated_tr_s,
			measured_height, simulated_height,
			measured_area, simulated_area,
			measured_wh_s, simulated_wh_s,
			dtr_s, dtr_pct, darea_pct, dheight_pct, dwh_pct
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, m := range comp.Matches {
		if _, err = stmt.ExecContext(
			ctx,
			m.ID, m.ComparisonID, m.MatchOrder, m.Status,
			m.MeasuredPeakID, m.SimulatedComponent,
			m.MeasuredTrS, m.SimulatedTrS,
			m.MeasuredHeight, m.SimulatedHeight,
			m.MeasuredArea, m.SimulatedArea,
			m.MeasuredWhS, m.SimulatedWhS,
			m.DtRS, m.DtRPct, m.DAreaPct, m.DHeightPct, m.DWhPct,
		); err != nil {
			return err
		}
	}

	err = tx.Commit()
	return err
}

func (r *SQLiteRepository) GetComparisonByID(ctx context.Context, comparisonID string) (PeakComparisonResult, error) {
	var c PeakComparisonResult
	err := r.db.QueryRowContext(ctx, `
		SELECT id, chromatogram_id, created_at, tolerance_s,
		       n_measured, n_simulated, n_matched, n_missing, n_extra,
		       mean_abs_dtr_pct, max_abs_dtr_pct, mean_abs_darea_pct, note
		FROM peak_comparisons
		WHERE id = ?
	`, strings.TrimSpace(comparisonID)).Scan(
		&c.ID, &c.ChromatogramID, &c.CreatedAt, &c.ToleranceS,
		&c.NMeasured, &c.NSimulated, &c.NMatched, &c.NMissing, &c.NExtra,
		&c.MeanAbsDtRPct, &c.MaxAbsDtRPct, &c.MeanAbsDAreaPct, &c.Note,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return PeakComparisonResult{}, ErrNotFound
		}
		return PeakComparisonResult{}, err
	}

	matches, err := r.loadMatches(ctx, c.ID)
	if err != nil {
		return PeakComparisonResult{}, err
	}
	c.Matches = matches
	return c, nil
}

func (r *SQLiteRepository) ListComparisonsByChromatogramID(ctx context.Context, chromatogramID string) ([]PeakComparisonResult, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, chromatogram_id, created_at, tolerance_s,
		       n_measured, n_simulated, n_matched, n_missing, n_extra,
		       mean_abs_dtr_pct, max_abs_dtr_pct, mean_abs_darea_pct, note
		FROM peak_comparisons
		WHERE chromatogram_id = ?
		ORDER BY created_at DESC, rowid DESC
	`, strings.TrimSpace(chromatogramID))
	if err != nil {
		return nil, err
	}

	list := make([]PeakComparisonResult, 0)
	for rows.Next() {
		var c PeakComparisonResult
		if err := rows.Scan(
			&c.ID, &c.ChromatogramID, &c.CreatedAt, &c.ToleranceS,
			&c.NMeasured, &c.NSimulated, &c.NMatched, &c.NMissing, &c.NExtra,
			&c.MeanAbsDtRPct, &c.MaxAbsDtRPct, &c.MeanAbsDAreaPct, &c.Note,
		); err != nil {
			_ = rows.Close()
			return nil, err
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	// Release the connection from the outer query before issuing child queries on a single-connection pool.
	if err := rows.Close(); err != nil {
		return nil, err
	}

	for i := range list {
		matches, err := r.loadMatches(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Matches = matches
	}
	return list, nil
}

func (r *SQLiteRepository) loadMatches(ctx context.Context, comparisonID string) ([]ComparisonMatchRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, comparison_id, match_order, status,
		       measured_peak_id, simulated_component,
		       measured_tr_s, simulated_tr_s,
		       measured_height, simulated_height,
		       measured_area, simulated_area,
		       measured_wh_s, simulated_wh_s,
		       dtr_s, dtr_pct, darea_pct, dheight_pct, dwh_pct
		FROM comparison_matches
		WHERE comparison_id = ?
		ORDER BY match_order ASC
	`, comparisonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	matches := make([]ComparisonMatchRecord, 0)
	for rows.Next() {
		var m ComparisonMatchRecord
		if err := rows.Scan(
			&m.ID, &m.ComparisonID, &m.MatchOrder, &m.Status,
			&m.MeasuredPeakID, &m.SimulatedComponent,
			&m.MeasuredTrS, &m.SimulatedTrS,
			&m.MeasuredHeight, &m.SimulatedHeight,
			&m.MeasuredArea, &m.SimulatedArea,
			&m.MeasuredWhS, &m.SimulatedWhS,
			&m.DtRS, &m.DtRPct, &m.DAreaPct, &m.DHeightPct, &m.DWhPct,
		); err != nil {
			return nil, err
		}
		matches = append(matches, m)
	}
	return matches, rows.Err()
}
