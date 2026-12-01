package compare

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/columnlib"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
)

type pureGoEngine struct{}

func (e *pureGoEngine) Version() (string, error) { return "0.1.0", nil }

func (e *pureGoEngine) ComputeM0Column(in engineclient.M0ColumnInput) (engineclient.M0ColumnResult, error) {
	H := in.VanDeemterAM + in.VanDeemterBM2S/in.LinearVelocityMS + in.VanDeemterCS*in.LinearVelocityMS
	N := in.ColumnLengthM / H
	tM := in.ColumnLengthM / in.LinearVelocityMS
	tR := tM * (1.0 + in.CapacityFactor)
	sigma := tR / math.Sqrt(N)
	return engineclient.M0ColumnResult{
		PlateHeightM:      H,
		PlateNumber:       N,
		OptimalVelocityMS: math.Sqrt(in.VanDeemterBM2S / in.VanDeemterCS),
		MinPlateHeightM:   in.VanDeemterAM + 2.0*math.Sqrt(in.VanDeemterBM2S*in.VanDeemterCS),
		DeadTimeS:         tM,
		RetentionTimeS:    tR,
		SigmaS:            sigma,
		PeakWidthBaseS:    4.0 * sigma,
		PeakWidthHalfS:    2.355 * sigma,
		PeakHeightSignal:  in.PeakAreaSignalS / (sigma * math.Sqrt(2.0*math.Pi)),
	}, nil
}

func (e *pureGoEngine) ComputeM0Resolution(in engineclient.M0ResolutionInput) (float64, error) {
	return 2.0 * math.Abs(in.RetentionTime2S-in.RetentionTime1S) / (in.PeakWidthBase1S + in.PeakWidthBase2S), nil
}

func (e *pureGoEngine) GenerateM1Chromatogram(cfg engineclient.M1Config, peaks []engineclient.M1PeakInput) (engineclient.M1ChromatogramResult, error) {
	n := int(math.Floor((cfg.EndTimeS-cfg.StartTimeS)/cfg.SampleIntervalS+1e-9)) + 1
	timeS := make([]float64, n)
	sig := make([]float64, n)
	metrics := make([]engineclient.M1PeakMetrics, len(peaks))
	for i := 0; i < n; i++ {
		timeS[i] = cfg.StartTimeS + float64(i)*cfg.SampleIntervalS
	}
	for pIdx, p := range peaks {
		h := p.PeakAreaSignalS / (p.SigmaS * math.Sqrt(2.0*math.Pi))
		metrics[pIdx] = engineclient.M1PeakMetrics{
			RetentionTimeS:   p.RetentionTimeS,
			SigmaS:           p.SigmaS,
			PeakWidthBaseS:   4.0 * p.SigmaS,
			PeakWidthHalfS:   2.355 * p.SigmaS,
			PeakAreaSignalS:  p.PeakAreaSignalS,
			PeakHeightSignal: h,
		}
		for i := 0; i < n; i++ {
			dt := timeS[i] - p.RetentionTimeS
			sig[i] += h * math.Exp(-(dt*dt)/(2.0*p.SigmaS*p.SigmaS))
		}
	}
	return engineclient.M1ChromatogramResult{TimeS: timeS, Signal: sig, Metrics: metrics}, nil
}

func (e *pureGoEngine) IntegrateTrapezoid(timeS, signal []float64) (float64, error) {
	area := 0.0
	for i := 1; i < len(timeS); i++ {
		area += 0.5 * (signal[i-1] + signal[i]) * (timeS[i] - timeS[i-1])
	}
	return area, nil
}

func (e *pureGoEngine) ApplyM2TCD(cfg engineclient.M2TcdConfig, timeS, moleFraction, out []float64) (engineclient.M2DetectorStats, error) {
	gain := cfg.TcdSensitivityPerWMK * (cfg.CarrierThermalCondWMK - cfg.ComponentThermalCondWMK)
	for i := range moleFraction {
		out[i] = gain * moleFraction[i]
	}
	return engineclient.M2DetectorStats{EffectiveGain: gain}, nil
}

func (e *pureGoEngine) ApplyM2FID(cfg engineclient.M2FidConfig, timeS, massFraction, out []float64) (engineclient.M2DetectorStats, error) {
	gain := cfg.FidCarbonFactorPerECN * cfg.EffectiveCarbonNumber * cfg.CarrierMassFlowKgS
	for i := range massFraction {
		out[i] = gain * massFraction[i]
	}
	return engineclient.M2DetectorStats{EffectiveGain: gain}, nil
}

func computeJ(P float64) float64 {
	dp := P - 1.0
	if math.Abs(dp) < 1e-12 {
		return 1.0 - 0.5*dp
	}
	return 3.0 * (P*P - 1.0) / (2.0 * (P*P*P - 1.0))
}

func (e *pureGoEngine) ComputeP4PressureDrop(in engineclient.P4PressureDropInput) (engineclient.P4PressureDropResult, error) {
	dp := (32.0 * in.ViscosityPaS * in.ColumnLengthM * in.AvgVelocityMS) / (in.InnerDiameterM * in.InnerDiameterM)
	pi := dp
	if in.OutletPressurePa > 0 {
		pi = in.OutletPressurePa + dp
	}
	return engineclient.P4PressureDropResult{
		PressureDropPa:           dp,
		InletPressurePa:          pi,
		CompressibilityJ:         1.0,
		AvgVelocityMS:            in.AvgVelocityMS,
		IncompressibleVelocityMS: in.AvgVelocityMS,
	}, nil
}

func (e *pureGoEngine) ComputeP4JamesMartin(in engineclient.P4JamesMartinInput) (engineclient.P4JamesMartinResult, error) {
	P := in.InletPressurePa / in.OutletPressurePa
	j := computeJ(P)
	uBar := in.OutletVelocityMS * j
	tM := in.ColumnLengthM / uBar
	return engineclient.P4JamesMartinResult{
		PressureRatio:      P,
		CompressibilityJ:   j,
		AvgVelocityMS:      uBar,
		CorrectedDeadTimeS: tM,
	}, nil
}

func (e *pureGoEngine) ComputeP4RetentionCorrected(in engineclient.P4RetentionInput) (engineclient.P4RetentionResult, error) {
	jm, _ := e.ComputeP4JamesMartin(engineclient.P4JamesMartinInput{
		ColumnLengthM:    in.ColumnLengthM,
		InletPressurePa:  in.InletPressurePa,
		OutletPressurePa: in.OutletPressurePa,
		OutletVelocityMS: in.OutletVelocityMS,
	})
	return engineclient.P4RetentionResult{
		PressureRatio:      jm.PressureRatio,
		CompressibilityJ:   jm.CompressibilityJ,
		AvgVelocityMS:      jm.AvgVelocityMS,
		CorrectedDeadTimeS: jm.CorrectedDeadTimeS,
		AdjustedRetentionS: jm.CorrectedDeadTimeS * in.CapacityFactor,
		RetentionTimeS:     jm.CorrectedDeadTimeS * (1.0 + in.CapacityFactor),
	}, nil
}

type stubColumnRepo struct {
	cols []columnlib.ColumnRecord
}

func (s *stubColumnRepo) ListAll(_ context.Context) ([]columnlib.ColumnRecord, error) {
	return s.cols, nil
}

func f64p(v float64) *float64 { return &v }

func buildTestService() *Service {
	eng := &pureGoEngine{}
	simSvc := simulation.NewService(eng, nil, nil)
	colSvc := columnlib.NewService(&stubColumnRepo{
		cols: []columnlib.ColumnRecord{
			{
				ID:                    "col-30m-250um",
				Manufacturer:          "Agilent J&W",
				ModelName:             "DB-5 (30m x 0.25mm)",
				ColumnType:            "capillary",
				LengthM:               f64p(30.0),
				InnerDiameterM:        f64p(2.5e-4),
				MinTempK:              f64p(213.15),
				MaxTempIsothermalK:    f64p(598.15),
				SupportedCarrierGases: []string{"He", "H2", "N2"},
				SupportedDetectors:    []string{"TCD", "FID"},
			},
			{
				ID:                    "col-60m-250um",
				Manufacturer:          "Agilent J&W",
				ModelName:             "DB-5 (60m x 0.25mm)",
				ColumnType:            "capillary",
				LengthM:               f64p(60.0),
				InnerDiameterM:        f64p(2.5e-4),
				MinTempK:              f64p(213.15),
				MaxTempIsothermalK:    f64p(598.15),
				SupportedCarrierGases: []string{"He", "H2", "N2"},
				SupportedDetectors:    []string{"TCD", "FID"},
			},
			{
				ID:                    "col-30m-100um",
				Manufacturer:          "Restek",
				ModelName:             "Rtx-5 (30m x 0.10mm)",
				ColumnType:            "capillary",
				LengthM:               f64p(30.0),
				InnerDiameterM:        f64p(1.0e-4),
				MinTempK:              f64p(213.15),
				MaxTempIsothermalK:    f64p(598.15),
				SupportedCarrierGases: []string{"He", "H2", "N2"},
				SupportedDetectors:    []string{"TCD", "FID"},
			},
			{
				ID:                    "col-wax-lowtemp",
				Manufacturer:          "Agilent J&W",
				ModelName:             "DB-WAX (max 523.15 K)",
				ColumnType:            "capillary",
				LengthM:               f64p(30.0),
				InnerDiameterM:        f64p(2.5e-4),
				MinTempK:              f64p(293.15),
				MaxTempIsothermalK:    f64p(523.15),
				SupportedCarrierGases: []string{"He", "H2", "N2"},
				SupportedDetectors:    []string{"TCD", "FID"},
			},
		},
	})
	return NewService(eng, simSvc, colSvc, nil)
}

func sampleSimInput() simulation.SimulationInput {
	return simulation.SimulationInput{
		Column: simulation.ColumnParams{
			ColumnLengthM:    30.0,
			InnerDiameterM:   2.5e-4,
			LinearVelocityMS: 0.30,
			VanDeemterAM:     0.0,
			VanDeemterBM2S:   4.5e-5,
			VanDeemterCS:     5.0e-4,
			FlowMode:         engineclient.FlowModeConstantFlow,
		},
		Carrier: simulation.CarrierParams{
			Name:               "He",
			MolarMassKgMol:     0.0040026,
			ThermalCondWMK:     0.15,
			CarrierMassFlowKgS: 1.924e-9,
			TemperatureMode:    simulation.TempModeIsothermal,
			ColumnTemperatureK: 373.15,
		},
		Components: []simulation.ComponentParams{
			{
				Name:                  "Comp1",
				CapacityFactor:        1.0,
				PeakAreaMoleFractionS: 0.02,
				MolarMassKgMol:        0.01604,
				ThermalCondWMK:        0.034,
				EffectiveCarbonNumber: 1.0,
			},
			{
				Name:                  "Comp2",
				CapacityFactor:        2.0,
				PeakAreaMoleFractionS: 0.02,
				MolarMassKgMol:        0.04410,
				ThermalCondWMK:        0.018,
				EffectiveCarbonNumber: 3.0,
			},
		},
		Sampling: simulation.SamplingParams{
			StartTimeS:        0.0,
			EndTimeS:          700.0,
			SampleIntervalS:   0.1,
			NoiseStddevSignal: 0.0,
			RandomSeed:        42,
		},
		Detector: simulation.DetectorParams{
			Type:                  simulation.DetectorTCD,
			TimeConstantTauS:      0.0,
			TcdSensitivityPerWMK:  2.0,
			SaturationLimitMolMol: 1.0,
		},
	}
}

func TestCompareReferenceCase1LengthAndP1(t *testing.T) {
	svc := buildTestService()
	in := sampleSimInput()
	piEqPo := 101325.0

	res, err := svc.Compare(context.Background(), CompareRequest{
		ColumnIDs: []string{"col-60m-250um", "col-30m-250um"},
		Input:     &in,
		Pressure: PressureParams{
			CarrierViscosityPaS: 2.30e-5,
			OutletPressurePa:    101325.0,
			InletPressurePa:     &piEqPo,
		},
	})
	if err != nil {
		t.Fatalf("Compare failed: %v", err)
	}
	if res.Count != 2 || res.Items[0].ColumnID != "col-60m-250um" || res.Items[1].ColumnID != "col-30m-250um" {
		t.Fatalf("expected input order preserved [60m, 30m], got %+v", res.Items)
	}

	c60, c30 := res.Items[0], res.Items[1]

	if len(c60.TimeS) == 0 || len(c60.Response) != len(c60.TimeS) || len(c30.TimeS) == 0 || len(c30.Response) != len(c30.TimeS) {
		t.Fatalf("expected non-empty time_s and response arrays on comparison items")
	}

	if math.Abs(c30.CompressibilityJ-1.0) > 1e-12 || math.Abs(c60.CompressibilityJ-1.0) > 1e-12 {
		t.Fatalf("expected j=1 at Pi==Po, got j30=%v j60=%v", c30.CompressibilityJ, c60.CompressibilityJ)
	}
	if math.Abs(c30.PressureDropPa-105984.0) > 1e-9 || math.Abs(c60.PressureDropPa-211968.0) > 1e-9 {
		t.Fatalf("unexpected pressure drops: 30m=%v 60m=%v", c30.PressureDropPa, c60.PressureDropPa)
	}
	if math.Abs(c30.Components[1].CorrectedRetentionTimeS-300.0) > 1e-9 || math.Abs(c60.Components[1].CorrectedRetentionTimeS-600.0) > 1e-9 {
		t.Fatalf("unexpected tR2: 30m=%v 60m=%v", c30.Components[1].CorrectedRetentionTimeS, c60.Components[1].CorrectedRetentionTimeS)
	}

	wantRs30 := 0.1 * math.Sqrt(100000.0)
	wantRs60 := 0.1 * math.Sqrt(200000.0)
	if math.Abs(*c30.MinResolution-wantRs30)/wantRs30 > 1e-9 || math.Abs(*c60.MinResolution-wantRs60)/wantRs60 > 1e-9 {
		t.Fatalf("unexpected Rs: 30m=%v (want %v), 60m=%v (want %v)", *c30.MinResolution, wantRs30, *c60.MinResolution, wantRs60)
	}
	if !(c60.Components[1].CorrectedRetentionTimeS > c30.Components[1].CorrectedRetentionTimeS && *c60.MinResolution > *c30.MinResolution) {
		t.Fatalf("longer column must increase both tR and Rs")
	}
}

func TestCompareReferenceCase2InnerDiameter(t *testing.T) {
	svc := buildTestService()
	in := sampleSimInput()

	res, err := svc.Compare(context.Background(), CompareRequest{
		ColumnIDs: []string{"col-30m-250um", "col-30m-100um"},
		Input:     &in,
		Pressure: PressureParams{
			CarrierViscosityPaS: 2.30e-5,
			OutletPressurePa:    101325.0,
		},
	})
	if err != nil {
		t.Fatalf("Compare failed: %v", err)
	}

	wide, narrow := res.Items[0], res.Items[1]
	if math.Abs(wide.PressureDropPa-105984.0) > 1e-9 || math.Abs(narrow.PressureDropPa-662400.0) > 1e-9 {
		t.Fatalf("unexpected dp: wide=%v narrow=%v", wide.PressureDropPa, narrow.PressureDropPa)
	}
	if math.Abs(narrow.PressureDropPa/wide.PressureDropPa-6.25) > 1e-12 {
		t.Fatalf("expected 6.25x pressure drop ratio, got %v", narrow.PressureDropPa/wide.PressureDropPa)
	}
	if !(narrow.PressureDropPa > wide.PressureDropPa && narrow.CompressibilityJ < wide.CompressibilityJ) {
		t.Fatalf("narrower inner diameter must increase pressure drop and decrease j")
	}
}

func TestCompareBoundariesAndApplicability(t *testing.T) {
	svc := buildTestService()
	in := sampleSimInput()
	ctx := context.Background()

	assertInvalidWithKeyword := func(name string, req CompareRequest, kw string) {
		t.Helper()
		_, err := svc.Compare(ctx, req)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("[%s] expected ErrInvalidInput, got %v", name, err)
		}
		if !strings.Contains(err.Error(), kw) {
			t.Fatalf("[%s] expected keyword %q in %q", name, kw, err.Error())
		}
	}

	assertInvalidWithKeyword("empty_column_ids", CompareRequest{
		ColumnIDs: []string{},
		Input:     &in,
		Pressure:  PressureParams{CarrierViscosityPaS: 2.3e-5, OutletPressurePa: 101325.0},
	}, "至少需要指定 1 根候选柱")

	assertInvalidWithKeyword("unknown_column_id", CompareRequest{
		ColumnIDs: []string{"col-does-not-exist"},
		Input:     &in,
		Pressure:  PressureParams{CarrierViscosityPaS: 2.3e-5, OutletPressurePa: 101325.0},
	}, "柱库中不存在该色谱柱")

	assertInvalidWithKeyword("missing_input_and_exp", CompareRequest{
		ColumnIDs: []string{"col-30m-250um"},
		Pressure:  PressureParams{CarrierViscosityPaS: 2.3e-5, OutletPressurePa: 101325.0},
	}, "需要实验参数")

	assertInvalidWithKeyword("nan_viscosity", CompareRequest{
		ColumnIDs: []string{"col-30m-250um"},
		Input:     &in,
		Pressure:  PressureParams{CarrierViscosityPaS: math.NaN(), OutletPressurePa: 101325.0},
	}, "压降公式")

	assertInvalidWithKeyword("zero_outlet_pressure", CompareRequest{
		ColumnIDs: []string{"col-30m-250um"},
		Input:     &in,
		Pressure:  PressureParams{CarrierViscosityPaS: 2.3e-5, OutletPressurePa: 0},
	}, "除零")

	lowPi := 90000.0
	assertInvalidWithKeyword("inlet_lt_outlet", CompareRequest{
		ColumnIDs: []string{"col-30m-250um"},
		Input:     &in,
		Pressure:  PressureParams{CarrierViscosityPaS: 2.3e-5, OutletPressurePa: 101325.0, InletPressurePa: &lowPi},
	}, "倒流")

	hotIn := sampleSimInput()
	hotIn.Carrier.ColumnTemperatureK = 560.0
	res, err := svc.Compare(ctx, CompareRequest{
		ColumnIDs: []string{"col-wax-lowtemp"},
		Input:     &hotIn,
		Pressure:  PressureParams{CarrierViscosityPaS: 2.3e-5, OutletPressurePa: 101325.0},
	})
	if err != nil {
		t.Fatalf("expected over-temp column to still be returned, got err=%v", err)
	}
	if res.Count != 1 || res.Items[0].Applicability != ApplicabilityNotApplicable {
		t.Fatalf("expected not_applicable for over-temp column, got %+v", res.Items[0])
	}
	if len(res.Items[0].ApplicabilityReasons) == 0 || res.Items[0].ApplicabilityReasons[0].Code != "EXCEEDS_MAX_TEMP" {
		t.Fatalf("expected EXCEEDS_MAX_TEMP reason, got %+v", res.Items[0].ApplicabilityReasons)
	}
}
