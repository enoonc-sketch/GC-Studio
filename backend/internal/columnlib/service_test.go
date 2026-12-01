package columnlib

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
)

type stubRepo struct {
	cols []ColumnRecord
}

func (s *stubRepo) ListAll(_ context.Context) ([]ColumnRecord, error) {
	return s.cols, nil
}

func f64ptr(v float64) *float64 { return &v }

func TestFilterHardConstraints(t *testing.T) {
	repo := &stubRepo{
		cols: []ColumnRecord{
			{
				ID:                    "col-db5",
				ModelName:             "DB-5",
				MinTempK:              f64ptr(213.15),
				MaxTempIsothermalK:    f64ptr(598.15),
				SupportedCarrierGases: []string{"He", "H2", "N2"},
				SupportedDetectors:    []string{"TCD", "FID"},
			},
			{
				ID:                    "col-wax",
				ModelName:             "DB-WAX",
				MinTempK:              f64ptr(293.15),
				MaxTempIsothermalK:    f64ptr(523.15),
				SupportedCarrierGases: []string{"He", "H2", "N2"},
				SupportedDetectors:    []string{"TCD", "FID"},
			},
			{
				ID:                    "col-molsieve",
				ModelName:             "HP-PLOT Molesieve 5A",
				MinTempK:              f64ptr(213.15),
				MaxTempIsothermalK:    f64ptr(573.15),
				SupportedCarrierGases: []string{"He", "Ar", "N2"},
				SupportedDetectors:    []string{"TCD"},
			},
			{
				ID:                    "col-null-temp",
				ModelName:             "Unknown-Temp-Col",
				MinTempK:              nil,
				MaxTempIsothermalK:    nil,
				SupportedCarrierGases: []string{"He"},
				SupportedDetectors:    []string{"TCD", "FID"},
			},
		},
	}

	svc := NewService(repo)
	ctx := context.Background()

	res, err := svc.FilterColumns(ctx, FilterRequest{
		OperatingTempK: f64ptr(550.0),
		CarrierGas:     "H2",
		DetectorType:   "FID",
	})
	if err != nil {
		t.Fatalf("FilterColumns failed: %v", err)
	}
	if res.EligibleCount != 1 || res.Eligible[0].ID != "col-db5" {
		t.Fatalf("expected only col-db5 eligible, got %+v", res.Eligible)
	}
	if res.RejectedCount != 3 {
		t.Fatalf("expected 3 rejected, got %d", res.RejectedCount)
	}

	// Reject NaN temperature with Chinese physical reason
	_, err = svc.FilterColumns(ctx, FilterRequest{OperatingTempK: f64ptr(math.NaN())})
	if !errors.Is(err, ErrInvalidFilter) || !strings.Contains(err.Error(), "绝对零度") {
		t.Fatalf("expected ErrInvalidFilter with reason for NaN temp, got %v", err)
	}

	// Reject unsupported detector with Chinese reason
	_, err = svc.FilterColumns(ctx, FilterRequest{DetectorType: "MS"})
	if !errors.Is(err, ErrInvalidFilter) || !strings.Contains(err.Error(), "V1.0") {
		t.Fatalf("expected ErrInvalidFilter with reason for invalid detector, got %v", err)
	}
}
