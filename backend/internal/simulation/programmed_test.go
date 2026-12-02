package simulation

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
)

func TestProgrammedZeroRampMatchesIsothermalPreview(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&mockEngine{}, nil, nil)

	isoIn := sampleSimInput(DetectorTCD)
	isoIn.Column.VanDeemterAM = 0.0
	isoIn.Components[0].CapacityFactor = 0.5
	isoIn.Components[1].CapacityFactor = 1.5
	isoIn.Sampling.StartTimeS = 0.0
	isoIn.Sampling.EndTimeS = 400.0
	isoIn.Sampling.SampleIntervalS = 0.075

	isoRes, err := svc.Preview(ctx, isoIn)
	if err != nil {
		t.Fatalf("isothermal Preview failed: %v", err)
	}

	// Zero-slope program with holds (total duration = 100 + 300 = 400 s > 0).
	progIn := ProgrammedPreviewInput{
		Column:   isoIn.Column,
		Carrier:  isoIn.Carrier,
		Sampling: isoIn.Sampling,
		Detector: isoIn.Detector,
		Components: []ProgrammedComponentInput{
			{
				ComponentParams: isoIn.Components[0],
				VanTHoff:        &VanTHoffInput{HasParams: true, RefTempK: 373.15, RefKPrime: 0.5, DeltaHJPerMol: 0},
			},
			{
				ComponentParams: isoIn.Components[1],
				VanTHoff:        &VanTHoffInput{HasParams: true, RefTempK: 373.15, RefKPrime: 1.5, DeltaHJPerMol: 0},
			},
		},
		TemperatureProg: TemperatureProgramInput{
			InitialTempK: 373.15,
			InitialHoldS: 100.0,
			Ramps: []RampSegmentInput{
				{RampRateKPerMin: 0.0, TargetTempK: 373.15},
			},
			FinalHoldS: 300.0,
		},
	}

	tpRes, err := svc.ProgrammedPreview(ctx, progIn, nil)
	if err != nil {
		t.Fatalf("ProgrammedPreview failed: %v", err)
	}

	if math.Abs(tpRes.TotalProgramDurationS-400.0) > 1e-12 {
		t.Fatalf("expected total duration 400 s, got %v", tpRes.TotalProgramDurationS)
	}
	if math.Abs(tpRes.Components[0].RetentionTimeS-isoRes.Components[0].M0.RetentionTimeS) > 1e-9 {
		t.Fatalf("tR1 mismatch vs preview: tp=%v iso=%v", tpRes.Components[0].RetentionTimeS, isoRes.Components[0].M0.RetentionTimeS)
	}
	if math.Abs(tpRes.Components[1].RetentionTimeS-isoRes.Components[1].M0.RetentionTimeS) > 1e-9 {
		t.Fatalf("tR2 mismatch vs preview: tp=%v iso=%v", tpRes.Components[1].RetentionTimeS, isoRes.Components[1].M0.RetentionTimeS)
	}
	if math.Abs(tpRes.TotalArea-isoRes.TotalArea)/isoRes.TotalArea > 1e-9 {
		t.Fatalf("total area mismatch vs preview: tp=%v iso=%v", tpRes.TotalArea, isoRes.TotalArea)
	}
}

func TestProgrammedSingleRampAgainstPythonReference(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&mockEngine{}, nil, nil)

	pi := 151987.5
	po := 101325.0
	etaRef := 2.30e-5
	refTemp := 373.15

	in := ProgrammedPreviewInput{
		Column: ColumnParams{
			ColumnLengthM:    30.0,
			InnerDiameterM:   2.5e-4,
			LinearVelocityMS: 0.30,
			VanDeemterAM:     0.0,
			VanDeemterBM2S:   4.5e-5,
			VanDeemterCS:     5.0e-4,
			FlowMode:         engineclient.FlowModeConstantFlow,
		},
		Carrier: CarrierParams{
			Name:               "He",
			MolarMassKgMol:     0.0040026,
			ThermalCondWMK:     0.15,
			CarrierMassFlowKgS: 1.924e-9,
			TemperatureMode:    TempModeIsothermal,
			ColumnTemperatureK: refTemp,
		},
		Components: []ProgrammedComponentInput{
			{
				ComponentParams: ComponentParams{
					Name:                  "TestAlkane",
					CapacityFactor:        1.0,
					PeakAreaMoleFractionS: 0.02,
					MolarMassKgMol:        0.04410,
					ThermalCondWMK:        0.018,
					EffectiveCarbonNumber: 3.0,
				},
				VanTHoff: &VanTHoffInput{
					HasParams:     true,
					RefTempK:      refTemp,
					RefKPrime:     1.0,
					DeltaHJPerMol: 25000.0,
				},
			},
		},
		Sampling: SamplingParams{
			StartTimeS:        0.0,
			EndTimeS:          660.0,
			SampleIntervalS:   0.1,
			NoiseStddevSignal: 0.0,
			RandomSeed:        42,
		},
		Detector: DetectorParams{
			Type:                  DetectorTCD,
			TimeConstantTauS:      0.0,
			TcdSensitivityPerWMK:  2.0,
			SaturationLimitMolMol: 1.0,
		},
		InletPressurePa:  &pi,
		OutletPressurePa: &po,
		RefViscosityPaS:  &etaRef,
		TemperatureProg: TemperatureProgramInput{
			InitialTempK: 353.15,
			InitialHoldS: 60.0,
			Ramps: []RampSegmentInput{
				{RampRateKPerMin: 10.0, TargetTempK: 413.15},
			},
			FinalHoldS: 240.0,
		},
	}

	const pythonRefTR = 462.931253536265
	res, err := svc.ProgrammedPreview(ctx, in, nil)
	if err != nil {
		t.Fatalf("ProgrammedPreview failed: %v", err)
	}
	if math.Abs(res.TotalProgramDurationS-660.0) > 1e-12 {
		t.Fatalf("expected total duration 660 s, got %v", res.TotalProgramDurationS)
	}
	relErr := math.Abs(res.Components[0].RetentionTimeS-pythonRefTR) / pythonRefTR
	if relErr >= 1e-3 {
		t.Fatalf("tR relative error %e exceeds 0.1%% (got=%v ref=%v)", relErr, res.Components[0].RetentionTimeS, pythonRefTR)
	}
}

func TestProgrammedPiEqualsPoRampAgainstPythonReference(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&mockEngine{}, nil, nil)

	pi := 101325.0
	po := 101325.0
	etaRef := 2.30e-5
	refTemp := 373.15

	in := ProgrammedPreviewInput{
		Column: ColumnParams{
			ColumnLengthM:    30.0,
			InnerDiameterM:   2.5e-4,
			LinearVelocityMS: 0.30,
			VanDeemterAM:     0.0,
			VanDeemterBM2S:   4.5e-5,
			VanDeemterCS:     5.0e-4,
			FlowMode:         engineclient.FlowModeConstantFlow,
		},
		Carrier: CarrierParams{
			Name:               "He",
			MolarMassKgMol:     0.0040026,
			ThermalCondWMK:     0.15,
			CarrierMassFlowKgS: 1.924e-9,
			TemperatureMode:    TempModeIsothermal,
			ColumnTemperatureK: refTemp,
		},
		Components: []ProgrammedComponentInput{
			{
				ComponentParams: ComponentParams{
					Name:                  "TestAlkane",
					CapacityFactor:        1.0,
					PeakAreaMoleFractionS: 0.02,
					MolarMassKgMol:        0.04410,
					ThermalCondWMK:        0.018,
					EffectiveCarbonNumber: 3.0,
				},
				VanTHoff: &VanTHoffInput{
					HasParams:     true,
					RefTempK:      refTemp,
					RefKPrime:     1.0,
					DeltaHJPerMol: 25000.0,
				},
			},
		},
		Sampling: SamplingParams{
			StartTimeS:        0.0,
			EndTimeS:          510.0,
			SampleIntervalS:   0.05,
			NoiseStddevSignal: 0.0,
			RandomSeed:        42,
		},
		Detector: DetectorParams{
			Type:                  DetectorTCD,
			TimeConstantTauS:      0.0,
			TcdSensitivityPerWMK:  2.0,
			SaturationLimitMolMol: 1.0,
		},
		InletPressurePa:  &pi,
		OutletPressurePa: &po,
		RefViscosityPaS:  &etaRef,
		TemperatureProg: TemperatureProgramInput{
			InitialTempK: 353.15,
			InitialHoldS: 30.0,
			Ramps: []RampSegmentInput{
				{RampRateKPerMin: 10.0, TargetTempK: 413.15},
			},
			FinalHoldS: 120.0,
		},
	}

	// Independent Python RK4 reference for Pi == Po with viscosity-scaled velocity: 176.569484694658 s
	const pythonRefTR = 176.569484694658
	res, err := svc.ProgrammedPreview(ctx, in, nil)
	if err != nil {
		t.Fatalf("ProgrammedPreview (Pi==Po) failed: %v", err)
	}
	relErr := math.Abs(res.Components[0].RetentionTimeS-pythonRefTR) / pythonRefTR
	if relErr >= 1e-3 {
		t.Fatalf("Pi==Po tR relative error %e exceeds 0.1%% (got=%v ref=%v)", relErr, res.Components[0].RetentionTimeS, pythonRefTR)
	}
}

func TestProgrammedBoundariesAndMissingVanTHoff(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&mockEngine{}, nil, nil)

	// Negative ramp rate rejected
	badRate := TemperatureProgramInput{
		InitialTempK: 353.15,
		Ramps:        []RampSegmentInput{{RampRateKPerMin: -1.0, TargetTempK: 373.15}},
	}
	if _, err := badRate.ComputeTotalDuration(); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "不支持降温段") {
		t.Fatalf("expected negative ramp error with reason, got %v", err)
	}

	badTarget := TemperatureProgramInput{
		InitialTempK: 380.0,
		Ramps:        []RampSegmentInput{{RampRateKPerMin: 5.0, TargetTempK: 360.0}},
	}
	if _, err := badTarget.ComputeTotalDuration(); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "低于当前温度") {
		t.Fatalf("expected lower target temp error with reason, got %v", err)
	}

	tooMany := TemperatureProgramInput{
		InitialTempK: 320.0,
		Ramps:        make([]RampSegmentInput, MaxProgramRamps+1),
	}
	for i := range tooMany.Ramps {
		tooMany.Ramps[i] = RampSegmentInput{RampRateKPerMin: 1.0, TargetTempK: 321.0 + float64(i)}
	}
	if _, err := tooMany.ComputeTotalDuration(); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "8 个升温段") {
		t.Fatalf("expected ramp count limit error with reason, got %v", err)
	}

	tooLong := TemperatureProgramInput{
		InitialTempK: 353.15,
		InitialHoldS: MaxProgramDuration + 10.0,
	}
	if _, err := tooLong.ComputeTotalDuration(); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "14400 s") {
		t.Fatalf("expected total duration limit error with reason, got %v", err)
	}

	inMissing := ProgrammedPreviewInput{
		Column: ColumnParams{
			ColumnLengthM: 30.0, InnerDiameterM: 2.5e-4, LinearVelocityMS: 0.30,
			VanDeemterBM2S: 4.5e-5, VanDeemterCS: 5.0e-4, FlowMode: engineclient.FlowModeConstantFlow,
		},
		Carrier: CarrierParams{
			Name: "He", MolarMassKgMol: 0.0040026, ThermalCondWMK: 0.15,
			CarrierMassFlowKgS: 1.924e-9, TemperatureMode: TempModeIsothermal, ColumnTemperatureK: 373.15,
		},
		Components: []ProgrammedComponentInput{
			{
				ComponentParams: ComponentParams{
					Name: "NoVTH", CapacityFactor: 1.0, PeakAreaMoleFractionS: 0.02,
					MolarMassKgMol: 0.01604, ThermalCondWMK: 0.034, EffectiveCarbonNumber: 1.0,
				},
				VanTHoff: nil,
			},
		},
		Sampling: SamplingParams{StartTimeS: 0, EndTimeS: 100, SampleIntervalS: 0.05},
		Detector: DetectorParams{Type: DetectorTCD, TcdSensitivityPerWMK: 2.0, SaturationLimitMolMol: 1.0},
		TemperatureProg: TemperatureProgramInput{
			InitialTempK: 353.15,
			Ramps:        []RampSegmentInput{{RampRateKPerMin: 5.0, TargetTempK: 393.15}},
		},
	}
	if _, err := svc.ProgrammedPreview(ctx, inMissing, nil); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "缺参数、不可算") {
		t.Fatalf("expected missing van 't Hoff error with marker, got %v", err)
	}
}
