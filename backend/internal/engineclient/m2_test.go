package engineclient

import (
	"errors"
	"math"
	"runtime"
	"strings"
	"testing"
)

func sampleTcdConfig() M2TcdConfig {
	return M2TcdConfig{
		CarrierThermalCondWMK:   0.15,
		ComponentThermalCondWMK: 0.025,
		TcdSensitivityPerWMK:    2.0,
		TimeConstantTauS:        0.5,
		BaselineOffsetMolMol:    0.0,
		BaselineDriftMolMolPerS: 0.0,
		SaturationLimitMolMol:   1.0,
	}
}

func sampleFidConfig() M2FidConfig {
	return M2FidConfig{
		CarrierMassFlowKgS:    2.0e-5,
		EffectiveCarbonNumber: 3.0,
		FidCarbonFactorPerECN: 1.0,
		TimeConstantTauS:      0.2,
		BaselineOffsetKgS:     0.0,
		BaselineDriftKgSPerS:  0.0,
		SaturationLimitKgS:    1.0e-2,
	}
}

func TestM2ConfigValidation(t *testing.T) {
	if err := sampleTcdConfig().Validate(); err != nil {
		t.Fatalf("expected valid TCD config, got %v", err)
	}
	if err := sampleFidConfig().Validate(); err != nil {
		t.Fatalf("expected valid FID config, got %v", err)
	}

	badTcd := sampleTcdConfig()
	badTcd.TimeConstantTauS = -0.1
	if err := badTcd.Validate(); err == nil {
		t.Fatalf("expected error for negative TCD tau_s")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeOutOfRange || !strings.Contains(engErr.Message, "发散") {
			t.Fatalf("expected %s with reason, got %v", ErrCodeOutOfRange, err)
		}
	}

	badFid := sampleFidConfig()
	badFid.EffectiveCarbonNumber = math.NaN()
	if err := badFid.Validate(); err == nil {
		t.Fatalf("expected error for NaN ECN")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeInvalidInput || !strings.Contains(engErr.Message, "NaN/Inf") {
			t.Fatalf("expected %s with reason, got %v", ErrCodeInvalidInput, err)
		}
	}

	badFidFlow := sampleFidConfig()
	badFidFlow.CarrierMassFlowKgS = 0
	if err := badFidFlow.Validate(); err == nil || !strings.Contains(err.Error(), "质量流量型") {
		t.Fatalf("expected reason for zero FID mass flow, got %v", err)
	}
}

func TestM2WindowsDLLDetectors(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows LazyDLL M2 test requires GOOS=windows; run gc_engine_m2_test on Linux or verify on Windows")
	}

	dllPath := resolveTestDLLPath()
	if dllPath == "" {
		t.Fatalf("gc_engine.dll not found; build engine first or set GCSTUDIO_ENGINE_DLL")
	}

	client := New(dllPath)
	if err := client.Load(); err != nil {
		t.Fatalf("Load(%q) failed: %v", dllPath, err)
	}

	m1Cfg := M1Config{
		StartTimeS:        0.0,
		EndTimeS:          100.0,
		SampleIntervalS:   0.1,
		BaselineSignal:    0.0,
		NoiseStddevSignal: 0.0,
		RandomSeed:        7,
	}
	peaks := []M1PeakInput{
		{
			RetentionTimeS:  50.0,
			SigmaS:          1.5,
			PeakAreaSignalS: 0.05,
			SpecMode:        PeakSpecArea,
		},
	}

	chrom, err := client.GenerateM1Chromatogram(m1Cfg, peaks)
	if err != nil {
		t.Fatalf("GenerateM1Chromatogram failed: %v", err)
	}

	tcdOut := make([]float64, len(chrom.TimeS))
	tcdStats, err := client.ApplyM2TCD(sampleTcdConfig(), chrom.TimeS, chrom.Signal, tcdOut)
	if err != nil {
		t.Fatalf("ApplyM2TCD failed: %v", err)
	}
	tcdArea, err := client.IntegrateTrapezoid(chrom.TimeS, tcdOut)
	if err != nil {
		t.Fatalf("IntegrateTrapezoid(TCD) failed: %v", err)
	}
	wantTcdArea := tcdStats.EffectiveGain * peaks[0].PeakAreaSignalS
	if math.Abs(tcdArea-wantTcdArea)/wantTcdArea > 5e-3 {
		t.Fatalf("TCD area mismatch: got=%v want=%v", tcdArea, wantTcdArea)
	}

	fidOut := make([]float64, len(chrom.TimeS))
	fidStats, err := client.ApplyM2FID(sampleFidConfig(), chrom.TimeS, chrom.Signal, fidOut)
	if err != nil {
		t.Fatalf("ApplyM2FID failed: %v", err)
	}
	fidArea, err := client.IntegrateTrapezoid(chrom.TimeS, fidOut)
	if err != nil {
		t.Fatalf("IntegrateTrapezoid(FID) failed: %v", err)
	}
	wantFidArea := fidStats.EffectiveGain * peaks[0].PeakAreaSignalS
	if math.Abs(fidArea-wantFidArea)/wantFidArea > 5e-3 {
		t.Fatalf("FID area mismatch: got=%v want=%v", fidArea, wantFidArea)
	}
}
