package engineclient

import (
	"errors"
	"math"
	"runtime"
	"strings"
	"testing"
)

func sampleM1Config() M1Config {
	return M1Config{
		StartTimeS:        0.0,
		EndTimeS:          100.0,
		SampleIntervalS:   0.1,
		BaselineSignal:    0.0,
		NoiseStddevSignal: 0.0,
		RandomSeed:        42,
	}
}

func sampleM1Peaks() []M1PeakInput {
	return []M1PeakInput{
		{
			RetentionTimeS:  50.0,
			SigmaS:          1.5,
			PeakAreaSignalS: 100.0,
			SpecMode:        PeakSpecArea,
		},
		{
			RetentionTimeS:   53.0,
			SigmaS:           1.2,
			PeakHeightSignal: 20.0,
			SpecMode:         PeakSpecHeight,
		},
	}
}

func TestM1InputValidation(t *testing.T) {
	cfg := sampleM1Config()
	peaks := sampleM1Peaks()
	if err := ValidateM1Inputs(cfg, peaks); err != nil {
		t.Fatalf("expected valid M1 inputs, got %v", err)
	}

	coarseCfg := cfg
	coarseCfg.SampleIntervalS = 0.30
	if err := ValidateM1Inputs(coarseCfg, peaks); err == nil {
		t.Fatalf("expected error for coarse sample_interval_s")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeCoarseSample || !strings.Contains(engErr.Message, "峰形失真") {
			t.Fatalf("expected %s with reason, got %v", ErrCodeCoarseSample, err)
		}
	}

	if err := ValidateM1Inputs(cfg, nil); err == nil {
		t.Fatalf("expected error for empty peaks")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeZeroLength || !strings.Contains(engErr.Message, "至少包含 1 个峰") {
			t.Fatalf("expected %s with reason, got %v", ErrCodeZeroLength, err)
		}
	}

	badCfg := cfg
	badCfg.EndTimeS = badCfg.StartTimeS
	if err := ValidateM1Inputs(badCfg, peaks); err == nil || !strings.Contains(err.Error(), "没有采样点") {
		t.Fatalf("expected reason for end_time_s <= start_time_s, got %v", err)
	}

	nanPeaks := sampleM1Peaks()
	nanPeaks[0].PeakAreaSignalS = math.NaN()
	if err := ValidateM1Inputs(cfg, nanPeaks); err == nil {
		t.Fatalf("expected error for NaN peak area")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeInvalidInput || !strings.Contains(engErr.Message, "NaN/Inf") {
			t.Fatalf("expected %s with reason, got %v", ErrCodeInvalidInput, err)
		}
	}
}

func TestM1WindowsDLLChromatogram(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows LazyDLL M1 test requires GOOS=windows; run gc_engine_m1_test on Linux or verify on Windows")
	}

	dllPath := resolveTestDLLPath()
	if dllPath == "" {
		t.Fatalf("gc_engine.dll not found; build engine first or set GCSTUDIO_ENGINE_DLL")
	}

	client := New(dllPath)
	if err := client.Load(); err != nil {
		t.Fatalf("Load(%q) failed: %v", dllPath, err)
	}

	cfg := sampleM1Config()
	peaks := sampleM1Peaks()

	res, err := client.GenerateM1Chromatogram(cfg, peaks)
	if err != nil {
		t.Fatalf("GenerateM1Chromatogram failed: %v", err)
	}
	if len(res.TimeS) != 1001 || len(res.Signal) != 1001 || len(res.Metrics) != 2 {
		t.Fatalf("unexpected output dimensions: time=%d signal=%d metrics=%d", len(res.TimeS), len(res.Signal), len(res.Metrics))
	}

	area, err := client.IntegrateTrapezoid(res.TimeS, res.Signal)
	if err != nil {
		t.Fatalf("IntegrateTrapezoid failed: %v", err)
	}

	expectedTotal := res.Metrics[0].PeakAreaSignalS + res.Metrics[1].PeakAreaSignalS
	relErr := math.Abs(area-expectedTotal) / expectedTotal
	if relErr > 5e-3 {
		t.Fatalf("trapezoid area error too large: got=%v expected=%v rel=%e", area, expectedTotal, relErr)
	}

	noisyCfg := cfg
	noisyCfg.BaselineSignal = 2.0
	noisyCfg.NoiseStddevSignal = 0.05
	noisyCfg.RandomSeed = 999

	r1, err := client.GenerateM1Chromatogram(noisyCfg, peaks)
	if err != nil {
		t.Fatalf("noisy run 1 failed: %v", err)
	}
	r2, err := client.GenerateM1Chromatogram(noisyCfg, peaks)
	if err != nil {
		t.Fatalf("noisy run 2 failed: %v", err)
	}
	for i := range r1.Signal {
		denom := math.Abs(r1.Signal[i])
		if denom == 0 {
			denom = 1
		}
		if math.Abs(r1.Signal[i]-r2.Signal[i])/denom > 1e-9 {
			t.Fatalf("reproducibility mismatch at %d: %v vs %v", i, r1.Signal[i], r2.Signal[i])
		}
	}
}
