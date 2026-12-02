package simulation

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/database"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/experiment"
)

// mockEngine implements M0/M1/M2 math in pure Go so Linux sandbox tests can exercise
// the full simulation orchestration without Windows LazyDLL.
type mockEngine struct {
	failM2 error
}

func (m *mockEngine) Version() (string, error) { return "0.1.0", nil }

func (m *mockEngine) ComputeM0Column(in engineclient.M0ColumnInput) (engineclient.M0ColumnResult, error) {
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

func (m *mockEngine) ComputeM0Resolution(in engineclient.M0ResolutionInput) (float64, error) {
	return 2.0 * math.Abs(in.RetentionTime2S-in.RetentionTime1S) / (in.PeakWidthBase1S + in.PeakWidthBase2S), nil
}

func (m *mockEngine) GenerateM1Chromatogram(cfg engineclient.M1Config, peaks []engineclient.M1PeakInput) (engineclient.M1ChromatogramResult, error) {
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

func (m *mockEngine) IntegrateTrapezoid(timeS, signal []float64) (float64, error) {
	area := 0.0
	for i := 1; i < len(timeS); i++ {
		area += 0.5 * (signal[i-1] + signal[i]) * (timeS[i] - timeS[i-1])
	}
	return area, nil
}

func (m *mockEngine) ApplyM2TCD(cfg engineclient.M2TcdConfig, timeS, moleFraction, out []float64) (engineclient.M2DetectorStats, error) {
	if m.failM2 != nil {
		return engineclient.M2DetectorStats{}, m.failM2
	}
	gain := cfg.TcdSensitivityPerWMK * (cfg.CarrierThermalCondWMK - cfg.ComponentThermalCondWMK)
	for i := range moleFraction {
		out[i] = gain * moleFraction[i]
	}
	return engineclient.M2DetectorStats{EffectiveGain: gain}, nil
}

func (m *mockEngine) ApplyM2FID(cfg engineclient.M2FidConfig, timeS, massFraction, out []float64) (engineclient.M2DetectorStats, error) {
	if m.failM2 != nil {
		return engineclient.M2DetectorStats{}, m.failM2
	}
	gain := cfg.FidCarbonFactorPerECN * cfg.EffectiveCarbonNumber * cfg.CarrierMassFlowKgS
	for i := range massFraction {
		out[i] = gain * massFraction[i]
	}
	return engineclient.M2DetectorStats{EffectiveGain: gain}, nil
}

type memRunRepo struct {
	runs map[string]database.SimulationRun
}

func newMemRunRepo() *memRunRepo { return &memRunRepo{runs: make(map[string]database.SimulationRun)} }

func (r *memRunRepo) Create(_ context.Context, run database.SimulationRun) error {
	r.runs[run.ID] = run
	return nil
}

func (r *memRunRepo) UpdateStatus(_ context.Context, run database.SimulationRun) error {
	r.runs[run.ID] = run
	return nil
}

func (r *memRunRepo) GetByID(_ context.Context, id string) (database.SimulationRun, error) {
	run, ok := r.runs[id]
	if !ok {
		return database.SimulationRun{}, database.ErrSimulationRunNotFound
	}
	return run, nil
}

func (r *memRunRepo) ListByExperimentID(_ context.Context, expID string) ([]database.SimulationRun, error) {
	var out []database.SimulationRun
	for _, run := range r.runs {
		if run.ExperimentID == expID {
			out = append(out, run)
		}
	}
	return out, nil
}

type memExpLoader struct {
	items map[string]experiment.Experiment
}

func (e *memExpLoader) GetByID(_ context.Context, id string) (experiment.Experiment, error) {
	exp, ok := e.items[id]
	if !ok {
		return experiment.Experiment{}, experiment.ErrNotFound
	}
	return exp, nil
}

func sampleSimInput(detectorType string) SimulationInput {
	return SimulationInput{
		Column: ColumnParams{
			ColumnLengthM:    30.0,
			InnerDiameterM:   2.5e-4,
			LinearVelocityMS: 0.30,
			VanDeemterAM:     1.0e-4,
			VanDeemterBM2S:   4.5e-5,
			VanDeemterCS:     5.0e-4,
			FlowMode:         engineclient.FlowModeConstantFlow,
		},
		Carrier: CarrierParams{
			Name:               "He",
			MolarMassKgMol:     0.0040026,
			ThermalCondWMK:     0.15,
			CarrierMassFlowKgS: 2.0e-5,
			TemperatureMode:    TempModeIsothermal,
			ColumnTemperatureK: 373.15,
		},
		Components: []ComponentParams{
			{
				Name:                  "Methane",
				CapacityFactor:        0.5,
				PeakAreaMoleFractionS: 0.02,
				MolarMassKgMol:        0.01604,
				ThermalCondWMK:        0.034,
				EffectiveCarbonNumber: 1.0,
			},
			{
				Name:                  "Propane",
				CapacityFactor:        1.5,
				PeakAreaMoleFractionS: 0.02,
				MolarMassKgMol:        0.04410,
				ThermalCondWMK:        0.018,
				EffectiveCarbonNumber: 3.0,
			},
		},
		Sampling: SamplingParams{
			StartTimeS:        0.0,
			EndTimeS:          400.0,
			SampleIntervalS:   0.1,
			NoiseStddevSignal: 0.0,
			RandomSeed:        42,
		},
		Detector: DetectorParams{
			Type:                  detectorType,
			TimeConstantTauS:      0.0,
			TcdSensitivityPerWMK:  2.0,
			SaturationLimitMolMol: 1.0,
			FidCarbonFactorPerECN: 1.0,
			SaturationLimitKgS:    1.0e-2,
		},
	}
}

func TestSimulationInputValidationReasons(t *testing.T) {
	cases := []struct {
		name   string
		det    string
		mutate func(*SimulationInput)
		wantKW string
	}{
		{"col_length_neg", DetectorTCD, func(in *SimulationInput) { in.Column.ColumnLengthM = -5 }, "死时间 tM=L/u"},
		{"velocity_zero", DetectorTCD, func(in *SimulationInput) { in.Column.LinearVelocityMS = 0 }, "除零"},
		{"vd_a_neg", DetectorTCD, func(in *SimulationInput) { in.Column.VanDeemterAM = -1e-4 }, "谱带展宽"},
		{"vd_b_zero", DetectorTCD, func(in *SimulationInput) { in.Column.VanDeemterBM2S = 0 }, "u_opt"},
		{"vd_c_neg", DetectorTCD, func(in *SimulationInput) { in.Column.VanDeemterCS = -1e-4 }, "u_opt"},
		{"flow_mode_bad", DetectorTCD, func(in *SimulationInput) { in.Column.FlowMode = 9 }, "恒流"},
		{"temp_mode_prog", DetectorTCD, func(in *SimulationInput) { in.Carrier.TemperatureMode = "programmed" }, "Van Deemter"},
		{"temp_zero", DetectorTCD, func(in *SimulationInput) { in.Carrier.ColumnTemperatureK = 0 }, "绝对零度"},
		{"carrier_mm_zero", DetectorTCD, func(in *SimulationInput) { in.Carrier.MolarMassKgMol = 0 }, "质量分数换算"},
		{"no_components", DetectorTCD, func(in *SimulationInput) { in.Components = nil }, "至少包含 1 个组分"},
		{"sampling_end_le_start", DetectorTCD, func(in *SimulationInput) { in.Sampling.EndTimeS = in.Sampling.StartTimeS }, "没有采样点"},
		{"sampling_dt_zero", DetectorTCD, func(in *SimulationInput) { in.Sampling.SampleIntervalS = 0 }, "除零"},
		{"noise_neg", DetectorTCD, func(in *SimulationInput) { in.Sampling.NoiseStddevSignal = -0.1 }, "统计意义"},
		{"detector_bad", DetectorTCD, func(in *SimulationInput) { in.Detector.Type = "MS" }, "TCD 或 FID"},
		{"tau_neg", DetectorTCD, func(in *SimulationInput) { in.Detector.TimeConstantTauS = -0.5 }, "发散"},
		{"tcd_sens_zero", DetectorTCD, func(in *SimulationInput) { in.Detector.TcdSensitivityPerWMK = 0 }, "极性反转"},
		{"fid_flow_zero", DetectorFID, func(in *SimulationInput) { in.Carrier.CarrierMassFlowKgS = 0 }, "质量流量型"},
		{"comp_k_neg", DetectorTCD, func(in *SimulationInput) { in.Components[0].CapacityFactor = -0.5 }, "分配比"},
		{"comp_area_neg", DetectorTCD, func(in *SimulationInput) { in.Components[0].PeakAreaMoleFractionS = -1 }, "进样总量"},
		{"comp_ecn_zero", DetectorFID, func(in *SimulationInput) { in.Components[0].EffectiveCarbonNumber = 0 }, "有效碳数"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := sampleSimInput(tc.det)
			tc.mutate(&in)
			err := in.Validate()
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
			if !strings.Contains(err.Error(), tc.wantKW) {
				t.Fatalf("expected reason keyword %q in %q", tc.wantKW, err.Error())
			}
			if !strings.Contains(err.Error(), "正确范围") {
				t.Fatalf("expected valid range hint in %q", err.Error())
			}
		})
	}
}

func TestMoleToMassFractionConversion(t *testing.T) {
	// He carrier (4.0026 g/mol), CH4 (16.04 g/mol) x1=0.01, C3H8 (44.10 g/mol) x2=0.02
	// x_He = 0.97
	// M_mix = 0.97*0.0040026 + 0.01*0.01604 + 0.02*0.04410 = 0.004924922 kg/mol
	mHe := 0.0040026
	mComps := []float64{0.01604, 0.04410}
	xCurves := [][]float64{{0.01}, {0.02}}

	wCurves, err := ConvertMoleFractionsToMassFractions(mHe, mComps, xCurves)
	if err != nil {
		t.Fatalf("ConvertMoleFractionsToMassFractions failed: %v", err)
	}

	mMix := 0.97*mHe + 0.01*0.01604 + 0.02*0.04410
	wantW1 := (0.01 * 0.01604) / mMix
	wantW2 := (0.02 * 0.04410) / mMix

	if math.Abs(wCurves[0][0]-wantW1) > 1e-12 {
		t.Fatalf("CH4 mass fraction mismatch: got=%v want=%v", wCurves[0][0], wantW1)
	}
	if math.Abs(wCurves[1][0]-wantW2) > 1e-12 {
		t.Fatalf("C3H8 mass fraction mismatch: got=%v want=%v", wCurves[1][0], wantW2)
	}
	// Verify mass fraction != mole fraction when component molar mass differs from carrier.
	if math.Abs(wCurves[1][0]-xCurves[1][0]) < 0.05 {
		t.Fatalf("expected propane mass fraction to differ significantly from mole fraction in He carrier")
	}
}

func TestPreviewDoesNotPersistAndRunReRunPreservesHistory(t *testing.T) {
	ctx := context.Background()
	runRepo := newMemRunRepo()
	inFID := sampleSimInput(DetectorFID)
	snap, _ := json.Marshal(inFID)
	expLoader := &memExpLoader{
		items: map[string]experiment.Experiment{
			"exp-1": {ID: "exp-1", Name: "FID Test", ParamsSnapshot: snap},
		},
	}

	svc := NewService(&mockEngine{}, runRepo, expLoader)

	// 1. Preview does not persist any run.
	prev, err := svc.Preview(ctx, inFID)
	if err != nil {
		t.Fatalf("Preview failed: %v", err)
	}
	if prev.ResponseUnit != "kg/s" || len(prev.Components) != 2 || len(prev.Resolutions) != 1 {
		t.Fatalf("unexpected preview result: %+v", prev)
	}
	if len(runRepo.runs) != 0 {
		t.Fatalf("Preview must not persist runs, found %d", len(runRepo.runs))
	}

	// 2. Run using saved experiment snapshot.
	run1, _, err := svc.Run(ctx, RunRequest{ExperimentID: "exp-1"})
	if err != nil {
		t.Fatalf("Run 1 failed: %v", err)
	}
	if run1.Status != StatusDone || run1.ResultChecksum == "" {
		t.Fatalf("expected done run with checksum, got %+v", run1)
	}

	// 3. Reopen and re-run same experiment with modified detector (TCD): must create a new record.
	inTCD := sampleSimInput(DetectorTCD)
	run2, res2, err := svc.Run(ctx, RunRequest{ExperimentID: "exp-1", Input: &inTCD})
	if err != nil {
		t.Fatalf("Run 2 (rerun) failed: %v", err)
	}
	if run2.ID == run1.ID {
		t.Fatalf("rerun must not overwrite original run ID %s", run1.ID)
	}
	if res2.ResponseUnit != "mol/mol" {
		t.Fatalf("expected mol/mol for TCD rerun, got %s", res2.ResponseUnit)
	}
	runs, _ := runRepo.ListByExperimentID(ctx, "exp-1")
	if len(runs) != 2 {
		t.Fatalf("expected 2 preserved run records, got %d", len(runs))
	}
}

func TestFailedRunPreservesFailureRecord(t *testing.T) {
	ctx := context.Background()
	runRepo := newMemRunRepo()
	in := sampleSimInput(DetectorTCD)
	snap, _ := json.Marshal(in)
	expLoader := &memExpLoader{
		items: map[string]experiment.Experiment{
			"exp-fail": {ID: "exp-fail", Name: "Fail Case", ParamsSnapshot: snap},
		},
	}

	svc := NewService(&mockEngine{failM2: errors.New("detector overflow")}, runRepo, expLoader)
	run, _, err := svc.Run(ctx, RunRequest{ExperimentID: "exp-fail"})
	if err == nil {
		t.Fatalf("expected error from failing engine")
	}
	if run.ID == "" || run.Status != StatusFailed || run.ErrorMessage == "" {
		t.Fatalf("expected preserved failed run record, got %+v", run)
	}
	stored, getErr := svc.GetRun(ctx, run.ID)
	if getErr != nil || stored.Status != StatusFailed {
		t.Fatalf("expected failed run to remain queryable, got %+v err=%v", stored, getErr)
	}
}
