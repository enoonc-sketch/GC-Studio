package engineclient

import (
	"errors"
	"math"
	"runtime"
	"testing"
)

func sampleM0Input() M0ColumnInput {
	return M0ColumnInput{
		ColumnLengthM:    30.0,
		LinearVelocityMS: 0.30,
		VanDeemterAM:     1.0e-4,
		VanDeemterBM2S:   4.5e-5,
		VanDeemterCS:     5.0e-4,
		CapacityFactor:   2.5,
		PeakAreaSignalS:  100.0,
		SampleIntervalS:  0.05,
		FlowMode:         FlowModeConstantFlow,
	}
}

func TestM0InputValidation(t *testing.T) {
	valid := sampleM0Input()
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid input, got %v", err)
	}

	cases := []struct {
		name     string
		mutate   func(*M0ColumnInput)
		wantCode string
	}{
		{"u_zero", func(in *M0ColumnInput) { in.LinearVelocityMS = 0 }, ErrCodeOutOfRange},
		{"b_zero", func(in *M0ColumnInput) { in.VanDeemterBM2S = 0 }, ErrCodeOutOfRange},
		{"c_neg", func(in *M0ColumnInput) { in.VanDeemterCS = -1e-4 }, ErrCodeOutOfRange},
		{"k_neg", func(in *M0ColumnInput) { in.CapacityFactor = -0.1 }, ErrCodeOutOfRange},
		{"dt_zero", func(in *M0ColumnInput) { in.SampleIntervalS = 0 }, ErrCodeOutOfRange},
		{"bad_flow_mode", func(in *M0ColumnInput) { in.FlowMode = 0 }, ErrCodeOutOfRange},
		{"nan_length", func(in *M0ColumnInput) { in.ColumnLengthM = math.NaN() }, ErrCodeInvalidInput},
		{"inf_velocity", func(in *M0ColumnInput) { in.LinearVelocityMS = math.Inf(1) }, ErrCodeInvalidInput},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := sampleM0Input()
			tc.mutate(&in)
			err := in.Validate()
			if err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			var engErr *EngineError
			if !errors.As(err, &engErr) || engErr.Code != tc.wantCode {
				t.Fatalf("expected %s, got %v", tc.wantCode, err)
			}
		})
	}

	badRs := M0ResolutionInput{RetentionTime1S: 100, PeakWidthBase1S: 0, RetentionTime2S: 110, PeakWidthBase2S: 5}
	if err := badRs.Validate(); err == nil {
		t.Fatalf("expected error for zero peak width in resolution input")
	}
}

func TestM0WindowsDLLAnalytical(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows LazyDLL M0 test requires GOOS=windows; run gc_engine_m0_test on Linux or verify on Windows")
	}

	dllPath := resolveTestDLLPath()
	if dllPath == "" {
		t.Fatalf("gc_engine.dll not found; build engine first or set GCSTUDIO_ENGINE_DLL")
	}

	client := New(dllPath)
	if err := client.Load(); err != nil {
		t.Fatalf("Load(%q) failed: %v", dllPath, err)
	}

	in := sampleM0Input()
	res1, err := client.ComputeM0Column(in)
	if err != nil {
		t.Fatalf("ComputeM0Column failed: %v", err)
	}
	res2, err := client.ComputeM0Column(in)
	if err != nil {
		t.Fatalf("second ComputeM0Column failed: %v", err)
	}

	assertRel := func(name string, got, want, tol float64) {
		t.Helper()
		rel := math.Abs(got-want) / math.Abs(want)
		if rel > tol {
			t.Fatalf("%s mismatch: got=%v want=%v rel=%e tol=%e", name, got, want, rel, tol)
		}
	}

	expectedSigma := 350.0 / math.Sqrt(75000.0)
	expectedHeight := 100.0 / (expectedSigma * math.Sqrt(2.0*math.Pi))

	assertRel("H", res1.PlateHeightM, 4.0e-4, 1e-9)
	assertRel("N", res1.PlateNumber, 75000.0, 1e-3)
	assertRel("tR", res1.RetentionTimeS, 350.0, 1e-3)
	assertRel("h_i", res1.PeakHeightSignal, expectedHeight, 5e-3)
	// Verify reconstructed peak area from h_i and sigma stays within <0.5% tolerance.
	reconstructedArea := res1.PeakHeightSignal * res1.SigmaS * math.Sqrt(2.0*math.Pi)
	assertRel("peak_area", reconstructedArea, in.PeakAreaSignalS, 5e-3)
	assertRel("repro_tR", res2.RetentionTimeS, res1.RetentionTimeS, 1e-9)

	rs, err := client.ComputeM0Resolution(M0ResolutionInput{
		RetentionTime1S: 350.0,
		PeakWidthBase1S: 5.0,
		RetentionTime2S: 362.0,
		PeakWidthBase2S: 7.0,
	})
	if err != nil {
		t.Fatalf("ComputeM0Resolution failed: %v", err)
	}
	assertRel("Rs", rs, 2.0, 1e-2)
}
