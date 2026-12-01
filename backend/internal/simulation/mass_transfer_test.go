package simulation

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
)

func f64p(v float64) *float64 { return &v }

func TestMassTransferGolayAndM0Degeneration(t *testing.T) {
	ctx := context.Background()
	svc := NewService(&mockEngine{}, nil, nil)

	in := MassTransferPreviewInput{
		Column: MassTransferColumnParams{
			ColumnGeometry:   "capillary",
			ColumnLengthM:    30.0,
			InnerDiameterM:   2.5e-4,
			FilmThicknessM:   2.5e-7,
			LinearVelocityMS: 0.30,
			FlowMode:         engineclient.FlowModeConstantFlow,
		},
		Carrier: CarrierParams{
			Name:               "He",
			MolarMassKgMol:     0.0040026,
			ThermalCondWMK:     0.15,
			CarrierMassFlowKgS: 1.924e-9,
			TemperatureMode:    TempModeIsothermal,
			ColumnTemperatureK: 373.15,
		},
		Components: []MassTransferComponentParams{
			{
				ComponentParams: ComponentParams{
					Name:                  "TestComp",
					CapacityFactor:        2.0,
					PeakAreaMoleFractionS: 100.0,
					MolarMassKgMol:        0.0441,
					ThermalCondWMK:        0.018,
					EffectiveCarbonNumber: 3.0,
				},
				MobileDiffusivityM2S:    f64p(3.5e-5),
				StationaryDiffusivityMS: f64p(1.0e-10),
				EmgTauS:                 0.0, // tau = 0 -> exact Gaussian degeneration
			},
		},
		Sampling: SamplingParams{
			StartTimeS:        250.0,
			EndTimeS:          350.0,
			SampleIntervalS:   0.05,
			NoiseStddevSignal: 0.0,
			RandomSeed:        42,
		},
		Detector: DetectorParams{
			Type:                  DetectorTCD,
			TimeConstantTauS:      0.0,
			TcdSensitivityPerWMK:  1.0 / (0.15 - 0.018), // gain = 1.0
			SaturationLimitMolMol: 1000.0,
		},
		VelocityGridMS: []float64{0.15, 0.30, 0.50},
	}

	res, err := svc.MassTransferPreview(ctx, in)
	if err != nil {
		t.Fatalf("MassTransferPreview failed: %v", err)
	}

	c := res.Components[0]
	// Hand-calculated Golay values (inner diameter dc form, denominator 96):
	// u_opt = 0.5768010147434185 m/s, H_min = 2.4271801959689158e-4 m
	// H(0.15, 0.30, 0.50) = [4.982266865079365e-4, 2.9645337301587303e-4, 2.452000661375661e-4]
	if math.Abs(c.M3Plate.OptimalVelocityMS-0.5768010147434185)/0.5768010147434185 > 1e-12 {
		t.Fatalf("u_opt mismatch: got=%v", c.M3Plate.OptimalVelocityMS)
	}
	if math.Abs(c.M3Plate.MinPlateHeightM-2.4271801959689158e-4)/2.4271801959689158e-4 > 1e-12 {
		t.Fatalf("H_min mismatch: got=%v", c.M3Plate.MinPlateHeightM)
	}
	wantCurve := []float64{
		4.982266865079365e-4,
		2.9645337301587303e-4,
		2.452000661375661e-4,
	}
	for idx, w := range wantCurve {
		if math.Abs(c.PlateHeightCurveM[idx]-w)/w > 1e-12 {
			t.Fatalf("H(u[%d]) mismatch: got=%v want=%v", idx, c.PlateHeightCurveM[idx], w)
		}
	}

	// Degeneration check: feed fitted (A, B, C) into isothermal M0/M1 Preview -> identical tR, sigma, and waveform within 1e-9
	isoIn := SimulationInput{
		Column: ColumnParams{
			ColumnLengthM:    30.0,
			InnerDiameterM:   2.5e-4,
			LinearVelocityMS: 0.30,
			VanDeemterAM:     c.M3Plate.EddyAM,
			VanDeemterBM2S:   c.M3Plate.LongitudinalBM2S,
			VanDeemterCS:     c.M3Plate.TotalCS,
			FlowMode:         engineclient.FlowModeConstantFlow,
		},
		Carrier:    in.Carrier,
		Components: []ComponentParams{in.Components[0].ComponentParams},
		Sampling:   in.Sampling,
		Detector:   in.Detector,
	}
	isoRes, err := svc.Preview(ctx, isoIn)
	if err != nil {
		t.Fatalf("isothermal Preview failed: %v", err)
	}
	if math.Abs(c.GaussianRetentionTimeS-isoRes.Components[0].M0.RetentionTimeS) > 1e-12 {
		t.Fatalf("M3->M0 tR mismatch: %v vs %v", c.GaussianRetentionTimeS, isoRes.Components[0].M0.RetentionTimeS)
	}
	if len(res.Response) != len(isoRes.Response) {
		t.Fatalf("response point count mismatch: %d vs %d", len(res.Response), len(isoRes.Response))
	}
	maxDiff := 0.0
	for idx := range res.Response {
		diff := math.Abs(res.Response[idx] - isoRes.Response[idx])
		if diff > maxDiff {
			maxDiff = diff
		}
	}
	if maxDiff >= 1e-9 {
		t.Fatalf("tau=0 EMG waveform max abs diff %e exceeds 1e-9 vs isothermal M1 Gaussian", maxDiff)
	}
}

func TestMassTransferEmgMomentsAsymmetryAndMissingDs(t *testing.T) {
	// Direct EMG reference check: area=100, tR=100, sigma=1.0, tau=1.0
	anal := analyzeM4PeakGo(engineclient.M4EmgPeakInput{
		RetentionTimeS:  100.0,
		SigmaS:          1.0,
		TauS:            1.0,
		PeakAreaSignalS: 100.0,
	})
	if math.Abs(anal.AreaM0SignalS-100.0) > 1e-12 ||
		math.Abs(anal.MeanTimeM1S-101.0) > 1e-12 ||
		math.Abs(anal.VarianceMu2S2-2.0) > 1e-12 ||
		math.Abs(anal.Skewness-0.7071067811865475) > 1e-9 {
		t.Fatalf("EMG moments mismatch: %+v", anal)
	}
	if math.Abs(anal.AsymmetryFactorAs-1.36218007) > 1e-6 ||
		math.Abs(anal.TailingFactorTf-1.18109003) > 1e-6 {
		t.Fatalf("EMG As/Tf mismatch: As=%v Tf=%v", anal.AsymmetryFactorAs, anal.TailingFactorTf)
	}

	// Missing Ds must be rejected with "缺参数、不可算"
	ctx := context.Background()
	svc := NewService(&mockEngine{}, nil, nil)
	missingDsIn := MassTransferPreviewInput{
		Column: MassTransferColumnParams{
			ColumnGeometry: "capillary", ColumnLengthM: 30.0, InnerDiameterM: 2.5e-4,
			FilmThicknessM: 2.5e-7, LinearVelocityMS: 0.30, FlowMode: 1,
		},
		Carrier: CarrierParams{
			Name: "He", MolarMassKgMol: 0.0040026, ThermalCondWMK: 0.15,
			CarrierMassFlowKgS: 1.924e-9, TemperatureMode: TempModeIsothermal, ColumnTemperatureK: 373.15,
		},
		Components: []MassTransferComponentParams{
			{
				ComponentParams: ComponentParams{
					Name: "NoDs", CapacityFactor: 1.0, PeakAreaMoleFractionS: 0.02,
					MolarMassKgMol: 0.01604, ThermalCondWMK: 0.034, EffectiveCarbonNumber: 1.0,
				},
				MobileDiffusivityM2S:    f64p(3.5e-5),
				StationaryDiffusivityMS: nil,
				EmgTauS:                 0.1,
			},
		},
		Sampling: SamplingParams{StartTimeS: 0, EndTimeS: 300, SampleIntervalS: 0.1},
		Detector: DetectorParams{Type: DetectorTCD, TcdSensitivityPerWMK: 2.0, SaturationLimitMolMol: 1.0},
	}
	if _, err := svc.MassTransferPreview(ctx, missingDsIn); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "缺参数、不可算") {
		t.Fatalf("expected missing Ds rejection with marker, got %v", err)
	}
}
