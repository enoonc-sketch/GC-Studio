package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/columnlib"
)

// ColumnRepo implements columnlib.Repository on SQLite.
type ColumnRepo struct {
	db *DB
}

// NewColumnRepo creates a ColumnRepo backed by db.
func NewColumnRepo(db *DB) *ColumnRepo {
	return &ColumnRepo{db: db}
}

func (r *ColumnRepo) ListAll(ctx context.Context) ([]columnlib.ColumnRecord, error) {
	rows, err := r.db.sqlDB.QueryContext(ctx, `
		SELECT
			c.id, c.manufacturer, c.model_name, c.column_type,
			c.stationary_phase_id, p.name, p.chemistry, p.polarity,
			c.source_ref, c.notes,
			s.length_m, s.inner_diameter_m, s.film_thickness_m,
			s.min_temp_k, s.max_temp_isothermal_k, s.max_temp_program_k,
			s.supported_carrier_gases, s.supported_detectors, s.source_ref
		FROM gc_columns c
		JOIN gc_stationary_phases p ON p.id = c.stationary_phase_id
		JOIN gc_column_specs s ON s.column_id = c.id
		ORDER BY c.id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list gc_columns: %w", err)
	}
	defer rows.Close()

	out := make([]columnlib.ColumnRecord, 0, 32)
	for rows.Next() {
		var rec columnlib.ColumnRecord
		var notes, carriers, detectors sql.NullString
		var lengthM, idM, filmM, minT, maxIsoT, maxProgT sql.NullFloat64

		if err := rows.Scan(
			&rec.ID, &rec.Manufacturer, &rec.ModelName, &rec.ColumnType,
			&rec.StationaryPhaseID, &rec.StationaryPhaseName, &rec.StationaryPhaseChem, &rec.Polarity,
			&rec.SourceRef, &notes,
			&lengthM, &idM, &filmM,
			&minT, &maxIsoT, &maxProgT,
			&carriers, &detectors, &rec.SpecSourceRef,
		); err != nil {
			return nil, fmt.Errorf("scan gc_column: %w", err)
		}

		rec.Notes = notes.String
		rec.LengthM = nullFloatPtr(lengthM)
		rec.InnerDiameterM = nullFloatPtr(idM)
		rec.FilmThicknessM = nullFloatPtr(filmM)
		rec.MinTempK = nullFloatPtr(minT)
		rec.MaxTempIsothermalK = nullFloatPtr(maxIsoT)
		rec.MaxTempProgramK = nullFloatPtr(maxProgT)
		rec.SupportedCarrierGases = splitCSV(carriers)
		rec.SupportedDetectors = splitCSV(detectors)

		out = append(out, rec)
	}
	return out, rows.Err()
}

func nullFloatPtr(n sql.NullFloat64) *float64 {
	if !n.Valid {
		return nil
	}
	v := n.Float64
	return &v
}

func splitCSV(n sql.NullString) []string {
	if !n.Valid || strings.TrimSpace(n.String) == "" {
		return nil
	}
	parts := strings.Split(n.String, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
