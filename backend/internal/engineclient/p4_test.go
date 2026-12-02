package engineclient

import (
	"errors"
	"math"
	"runtime"
	"strings"
	"testing"
)

func TestP4InputValidation(t *testing.T) {
	jmOK := P4JamesMartinInput{
		ColumnLengthM:    30.0,
		InletPressurePa:  202650.0,
		OutletPressurePa: 101325.0,
		OutletVelocityMS: 0.43,
	}
	if err := jmOK.Validate(); err != nil {
		t.Fatalf("expected valid James-Martin input, got %v", err)
	}

	jmEqual := jmOK
	jmEqual.InletPressurePa = jmEqual.OutletPressurePa
	if err := jmEqual.Validate(); err != nil {
		t.Fatalf("expected Pi == Po to pass validation, got %v", err)
	}

	jmLess := jmOK
	jmLess.InletPressurePa = 90000.0
	if err := jmLess.Validate(); err == nil {
		t.Fatalf("expected error for Pi < Po")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeOutOfRange || !strings.Contains(engErr.Message, "倒流") {
			t.Fatalf("expected %s with reason, got %v", ErrCodeOutOfRange, err)
		}
	}

	pdEqual := P4PressureDropInput{
		ColumnLengthM:    30.0,
		InnerDiameterM:   2.5e-4,
		ViscosityPaS:     2.3e-5,
		InletPressurePa:  101325.0,
		OutletPressurePa: 101325.0,
		Mode:             P4PressureInverse,
	}
	if err := pdEqual.Validate(); err != nil {
		t.Fatalf("expected inverse pressure drop with Pi == Po to pass validation, got %v", err)
	}

	jmNaN := jmOK
	jmNaN.InletPressurePa = math.NaN()
	if err := jmNaN.Validate(); err == nil {
		t.Fatalf("expected error for NaN Pi")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeInvalidInput || !strings.Contains(engErr.Message, "NaN/Inf") {
			t.Fatalf("expected %s with reason, got %v", ErrCodeInvalidInput, err)
		}
	}

	kovatsOut := P4KovatsInput{
		AlkaneCarbonN:     10,
		AdjustedTrNS:      100.0,
		AdjustedTrN1S:     200.0,
		AdjustedTrTargetS: 201.0,
	}
	if err := kovatsOut.Validate(); err == nil || !strings.Contains(err.Error(), "外推") {
		t.Fatalf("expected reason for target outside bracket, got %v", err)
	}

	pdBadMode := P4PressureDropInput{
		ColumnLengthM:  30.0,
		InnerDiameterM: 2.5e-4,
		ViscosityPaS:   2.3e-5,
		Mode:           99,
	}
	if err := pdBadMode.Validate(); err == nil || !strings.Contains(err.Error(), "正向压降") {
		t.Fatalf("expected reason for invalid pressure drop mode, got %v", err)
	}

	// P4.5 Kovats invert & LRI invert validation
	invLow := P4KovatsInvertInput{AlkaneCarbonN: 10, KovatsIndex: 99.0, AdjustedTrNS: 100.0, AdjustedTrN1S: 200.0, DeadTimeS: 50.0}
	if err := invLow.Validate(); err == nil || !strings.Contains(err.Error(), "I >= 100") {
		t.Fatalf("expected reason for I < 100, got %v", err)
	}

	invBracket := P4KovatsInvertInput{AlkaneCarbonN: 10, KovatsIndex: 1120.0, AdjustedTrNS: 100.0, AdjustedTrN1S: 200.0, DeadTimeS: 50.0}
	if err := invBracket.Validate(); err == nil || !strings.Contains(err.Error(), "不可外推") {
		t.Fatalf("expected reason for I outside [100n, 100(n+1)], got %v", err)
	}

	lriBad := P4LriInvertInput{AlkaneCarbonN: 10, LriIndex: 1050.0, TrNS: 300.0, TrN1S: 250.0}
	if err := lriBad.Validate(); err == nil || !strings.Contains(err.Error(), "严格递增") {
		t.Fatalf("expected reason for non-monotonic LRI ladder, got %v", err)
	}
}

func TestP4WindowsDLLReferenceCases(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows LazyDLL P4 test requires GOOS=windows; run gc_engine_p4_test on Linux or verify on Windows")
	}

	dllPath := resolveTestDLLPath()
	if dllPath == "" {
		t.Fatalf("gc_engine.dll not found; build engine first or set GCSTUDIO_ENGINE_DLL")
	}

	client := New(dllPath)
	if err := client.Load(); err != nil {
		t.Fatalf("Load(%q) failed: %v", dllPath, err)
	}

	eqRes, err := client.ComputeP4JamesMartin(P4JamesMartinInput{
		ColumnLengthM:    30.0,
		InletPressurePa:  101325.0,
		OutletPressurePa: 101325.0,
		OutletVelocityMS: 0.30,
	})
	if err != nil {
		t.Fatalf("ComputeP4JamesMartin(Pi==Po) failed: %v", err)
	}
	if math.Abs(eqRes.CompressibilityJ-1.0) > 1e-12 || math.Abs(eqRes.CorrectedDeadTimeS-100.0) > 1e-12 {
		t.Fatalf("unexpected P=1 result: %+v", eqRes)
	}

	pdRes, err := client.ComputeP4PressureDrop(P4PressureDropInput{
		ColumnLengthM:    30.0,
		InnerDiameterM:   2.5e-4,
		ViscosityPaS:     2.30e-5,
		InletPressurePa:  202650.0,
		OutletPressurePa: 101325.0,
		Mode:             P4PressureInverse,
	})
	if err != nil {
		t.Fatalf("ComputeP4PressureDrop(inverse) failed: %v", err)
	}
	if math.Abs(pdRes.CompressibilityJ-9.0/14.0) > 1e-12 {
		t.Fatalf("unexpected j: %v", pdRes.CompressibilityJ)
	}

	retRes, err := client.ComputeP4RetentionCorrected(P4RetentionInput{
		ColumnLengthM:    30.0,
		InletPressurePa:  202650.0,
		OutletPressurePa: 101325.0,
		OutletVelocityMS: pdRes.OutletVelocityMS,
		CapacityFactor:   2.5,
	})
	if err != nil {
		t.Fatalf("ComputeP4RetentionCorrected failed: %v", err)
	}
	if math.Abs(retRes.RetentionTimeS-379.6522740356937)/379.6522740356937 > 1e-12 {
		t.Fatalf("unexpected tR: %v", retRes.RetentionTimeS)
	}

	origTrPrime := 100.0 * math.Sqrt(2.0)
	idx, err := client.ComputeP4KovatsIndex(P4KovatsInput{
		AlkaneCarbonN:     10,
		AdjustedTrNS:      100.0,
		AdjustedTrN1S:     200.0,
		AdjustedTrTargetS: origTrPrime,
	})
	if err != nil {
		t.Fatalf("ComputeP4KovatsIndex failed: %v", err)
	}
	if math.Abs(idx-1050.0) > 1e-12 {
		t.Fatalf("unexpected Kovats index: %v", idx)
	}

	invRes, err := client.ComputeP4KovatsInvert(P4KovatsInvertInput{
		AlkaneCarbonN: 10,
		KovatsIndex:   idx,
		AdjustedTrNS:  100.0,
		AdjustedTrN1S: 200.0,
		DeadTimeS:     60.0,
	})
	if err != nil {
		t.Fatalf("ComputeP4KovatsInvert failed: %v", err)
	}
	if math.Abs(invRes.AdjustedTrTargetS-origTrPrime) > 1e-12 {
		t.Fatalf("Kovats round-trip mismatch: got=%v want=%v", invRes.AdjustedTrTargetS, origTrPrime)
	}

	lriTr, err := client.ComputeP4LriInvert(P4LriInvertInput{
		AlkaneCarbonN: 10,
		LriIndex:      1025.0,
		TrNS:          300.0,
		TrN1S:         360.0,
	})
	if err != nil {
		t.Fatalf("ComputeP4LriInvert failed: %v", err)
	}
	if math.Abs(lriTr-315.0) > 1e-12 {
		t.Fatalf("unexpected LRI retention time: %v", lriTr)
	}
}
