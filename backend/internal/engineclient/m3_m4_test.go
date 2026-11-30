package engineclient

import (
	"errors"
	"strings"
	"testing"
)

func TestM3M4Validation(t *testing.T) {
	validM3 := M3PlateInput{
		ColumnGeometry:          M3ColumnCapillaryWCOT,
		HasDs:                   1,
		ColumnLengthM:           30.0,
		InnerDiameterM:          2.5e-4,
		FilmThicknessM:          2.5e-7,
		TortuosityGammaM:        1.0,
		MobileDiffusivityM2S:    3.5e-5,
		StationaryDiffusivityMS: 1.0e-10,
		CapacityFactor:          2.0,
		LinearVelocityMS:        0.30,
	}
	if err := validM3.Validate(); err != nil {
		t.Fatalf("expected valid M3 input, got %v", err)
	}

	missingDs := validM3
	missingDs.HasDs = 0
	if err := missingDs.Validate(); err == nil {
		t.Fatalf("expected error for missing Ds")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeMissingDs || !strings.Contains(engErr.Message, "缺参数、不可算") {
			t.Fatalf("expected %s with marker, got %v", ErrCodeMissingDs, err)
		}
	}

	badTau := M4EmgPeakInput{RetentionTimeS: 100, SigmaS: 1.0, TauS: -0.5, PeakAreaSignalS: 10}
	if err := badTau.Validate(); err == nil || !strings.Contains(err.Error(), "不能为负") {
		t.Fatalf("expected negative tau rejection with reason, got %v", err)
	}
}
