package engineclient

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestTpValidation(t *testing.T) {
	progOK := TpProgram{
		InitialTempK: 353.15,
		InitialHoldS: 60.0,
		Ramps: []TpRampSegment{
			{RampRateKPerMin: 10.0, TargetTempK: 413.15},
		},
		FinalHoldS: 120.0,
	}
	if err := progOK.Validate(); err != nil {
		t.Fatalf("expected valid program, got %v", err)
	}

	// Negative ramp rate rejected
	negRamp := TpProgram{
		InitialTempK: 373.15,
		Ramps:        []TpRampSegment{{RampRateKPerMin: -2.0, TargetTempK: 400.0}},
	}
	if err := negRamp.Validate(); err == nil || !strings.Contains(err.Error(), "负斜率降温") {
		t.Fatalf("expected negative ramp rejection with reason, got %v", err)
	}

	// Target temp below current temp rejected
	lowerT := TpProgram{
		InitialTempK: 390.0,
		Ramps:        []TpRampSegment{{RampRateKPerMin: 5.0, TargetTempK: 370.0}},
	}
	if err := lowerT.Validate(); err == nil || !strings.Contains(err.Error(), "目标温度低于当前温度") {
		t.Fatalf("expected lower target temp rejection with reason, got %v", err)
	}

	// More than 8 ramps rejected
	manyRamps := TpProgram{
		InitialTempK: 320.0,
		Ramps:        make([]TpRampSegment, TpMaxRamps+1),
	}
	for i := range manyRamps.Ramps {
		manyRamps.Ramps[i] = TpRampSegment{RampRateKPerMin: 1.0, TargetTempK: 321.0 + float64(i)}
	}
	if err := manyRamps.Validate(); err == nil || !strings.Contains(err.Error(), "8 个升温段") {
		t.Fatalf("expected >8 ramps rejection with reason, got %v", err)
	}

	// Missing van 't Hoff params rejected
	missingVth := TpVanTHoffParams{HasParams: 0}
	if err := missingVth.Validate(); err == nil || !strings.Contains(err.Error(), "不可编造参数") {
		t.Fatalf("expected missing van 't Hoff rejection with reason, got %v", err)
	}

	// NaN rejected
	badVth := TpVanTHoffParams{RefTempK: math.NaN(), RefKPrime: 1.0, DeltaHJPerMol: 1000.0, HasParams: 1}
	if err := badVth.Validate(); err == nil {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeInvalidInput {
			t.Fatalf("expected %s, got %v", ErrCodeInvalidInput, err)
		}
	}
}
