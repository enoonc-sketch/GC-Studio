package instrument

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
	_ "modernc.org/sqlite"
)

func openTestSQLite(t *testing.T) *sql.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test_p61.db")
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	ddl := `
CREATE TABLE instruments (
	id TEXT PRIMARY KEY,
	config_json TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE instrument_runs (
	id TEXT PRIMARY KEY,
	instrument_id TEXT NOT NULL REFERENCES instruments(id) ON DELETE CASCADE,
	status TEXT NOT NULL,
	temp_program_json TEXT NOT NULL,
	metrics_json TEXT NOT NULL,
	peaks_summary_json TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE run_events (
	id TEXT PRIMARY KEY,
	run_id TEXT NOT NULL REFERENCES instrument_runs(id) ON DELETE CASCADE,
	seq INTEGER NOT NULL,
	sim_time_s REAL NOT NULL,
	recorded_at TEXT NOT NULL,
	event TEXT NOT NULL,
	detail TEXT NOT NULL DEFAULT ''
);`
	if _, err := db.Exec(ddl); err != nil {
		t.Fatalf("create tables failed: %v", err)
	}
	return db
}

type stubProgSim struct {
	res simulation.ProgrammedPreviewResult
	err error
}

func (s *stubProgSim) ProgrammedPreview(_ context.Context, in simulation.ProgrammedPreviewInput, _ simulation.ColumnConstraintChecker) (simulation.ProgrammedPreviewResult, error) {
	if s.err != nil {
		return simulation.ProgrammedPreviewResult{}, s.err
	}
	if err := in.Validate(); err != nil {
		return simulation.ProgrammedPreviewResult{}, err
	}
	return s.res, nil
}

func (s *stubProgSim) ProgrammedPreviewWithTrajectory(ctx context.Context, in simulation.ProgrammedPreviewInput, _ []simulation.TrajectoryPoint, colChecker simulation.ColumnConstraintChecker) (simulation.ProgrammedPreviewResult, error) {
	return s.ProgrammedPreview(ctx, in, colChecker)
}

func sampleProgrammedInput() simulation.ProgrammedPreviewInput {
	return simulation.ProgrammedPreviewInput{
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
		Components: []simulation.ProgrammedComponentInput{
			{
				ComponentParams: simulation.ComponentParams{
					Name:                  "Methane",
					CapacityFactor:        0.5,
					PeakAreaMoleFractionS: 0.02,
					MolarMassKgMol:        0.01604,
					ThermalCondWMK:        0.034,
					EffectiveCarbonNumber: 1.0,
				},
				VanTHoff: &simulation.VanTHoffInput{
					HasParams:     true,
					RefTempK:      373.15,
					RefKPrime:     0.5,
					DeltaHJPerMol: 15000.0,
				},
			},
		},
		Sampling: simulation.SamplingParams{
			StartTimeS:      0.0,
			EndTimeS:        120.0,
			SampleIntervalS: 0.05,
		},
		Detector: simulation.DetectorParams{
			Type:                  simulation.DetectorTCD,
			TcdSensitivityPerWMK:  2.0,
			SaturationLimitMolMol: 1.0,
		},
		TemperatureProg: simulation.TemperatureProgramInput{
			InitialTempK: 353.15,
			InitialHoldS: 30.0,
			Ramps: []simulation.RampSegmentInput{
				{RampRateKPerMin: 10.0, TargetTempK: 393.15},
			},
			FinalHoldS: 30.0,
		},
	}
}

// Reference Case 1: Hand-calculated discrete PID step response.
// T_amb = 298.15 K, T0 = 298.15 K, T_set = 348.15 K (+50 K step)
// Kp = 2.0, Ki = 0.05, Kd = 0.5, k_heat = 20.0, k_loss = 4.0, C = 200.0, dt = 1.0 s
// Analytical discrete steps:
//
//	k=0: T=298.15,   P=100.000 -> T1=308.15
//	k=1: T=308.15,   P=77.000  -> T2=315.65
//	k=2: T=315.65,   P=64.875  -> T3=321.7875
//	k=3: T=321.7875, P=54.599375 -> T4=326.7746875
func TestPIDStepResponseHandCalculatedReference(t *testing.T) {
	cfg := OvenConfig{
		SetpointTempK:  348.15,
		CurrentTempK:   298.15,
		PidKp:          2.0,
		PidKi:          0.05,
		PidKd:          0.5,
		KHeat:          20.0,
		KLoss:          4.0,
		HeatCapacityC:  200.0,
		AmbientTempK:   298.15,
		TempToleranceK: 1.0,
		DtS:            1.0,
	}

	traj := SimulateOvenStepResponse(cfg, 298.15, 348.15, 4)
	if len(traj) != 5 {
		t.Fatalf("expected 5 points, got %d", len(traj))
	}

	wantTemps := []float64{298.15, 308.15, 315.65, 321.7875, 326.7746875}
	wantPower := []float64{100.0, 77.0, 64.875, 54.599375}
	for k, wt := range wantTemps {
		if math.Abs(traj[k].ActualTempK-wt) > 1e-9 {
			t.Fatalf("step %d temp mismatch: got=%.10f want=%.10f", k, traj[k].ActualTempK, wt)
		}
	}
	for k, wp := range wantPower {
		if math.Abs(traj[k].PowerPct-wp) > 1e-9 {
			t.Fatalf("step %d power mismatch: got=%.10f want=%.10f", k, traj[k].PowerPct, wp)
		}
	}
}

// Reference Case 2: Full run lifecycle, state timeline order, metrics, and peak summary parity with ProgrammedPreview.
func TestFullRunLifecycleAndPeakSummaryParity(t *testing.T) {
	ctx := context.Background()
	db := openTestSQLite(t)
	repo := NewSQLiteRepository(db)

	expectedPreview := simulation.ProgrammedPreviewResult{
		DetectorType:          simulation.DetectorTCD,
		ResponseUnit:          "mol/mol",
		TotalProgramDurationS: 300.0,
		TimeS:                 []float64{0.0, 0.5, 1.0},
		Response:              []float64{0.0, 0.25, 0.0},
		Components: []simulation.ProgrammedComponentResult{
			{
				Name:             "Methane",
				RetentionTimeS:   142.5,
				ElutionTempK:     371.9,
				KPrimeAtElution:  0.48,
				SigmaS:           0.45,
				PeakWidthBaseS:   1.8,
				PeakWidthHalfS:   1.06,
				PeakHeightSignal: 0.0177,
				IntegratedArea:   0.02,
			},
		},
	}

	svc := NewService(repo, &stubProgSim{res: expectedPreview}, nil)
	cfg := DefaultInstrumentConfig()
	if _, err := svc.UpsertConfig(ctx, cfg); err != nil {
		t.Fatalf("UpsertConfig failed: %v", err)
	}

	runResp, err := svc.StartRun(ctx, StartRunRequest{
		Simulation: sampleProgrammedInput(),
	})
	if err != nil {
		t.Fatalf("StartRun failed: %v", err)
	}

	wantOrder := []string{StateReady, StateInject, StateRunning, StateCooling, StateReady}
	if len(runResp.Events) != len(wantOrder) {
		t.Fatalf("expected %d events, got %d", len(wantOrder), len(runResp.Events))
	}
	for i, w := range wantOrder {
		if runResp.Events[i].Event != w {
			t.Fatalf("event[%d] expected %s, got %s", i, w, runResp.Events[i].Event)
		}
	}

	// Wiring check only: stubProgSim returns the same fixed result for both methods, so this test verifies
	// StartRun invokes ProgrammedPreviewWithTrajectory and populates oven_trajectory without testing coupling accuracy.
	// Coupling accuracy is verified in coupled_test.go (TestCoupledDegenerationMatchesProgrammedPreview < 1e-9 and TestCoupledThermalAndPressureLagAgainstPythonReference).
	if len(runResp.PeaksSummary) != 1 || runResp.PeaksSummary[0].RetentionTimeS != expectedPreview.Components[0].RetentionTimeS {
		t.Fatalf("peaks_summary mismatch vs stub coupled result: %+v", runResp.PeaksSummary)
	}
	if len(runResp.TimeS) != 3 || len(runResp.Response) != 3 {
		t.Fatalf("expected full chromatogram arrays on StartRunResponse")
	}
	if nTraj := len(runResp.OvenTrajectory.TimeS); nTraj != 301 || len(runResp.OvenTrajectory.ActualTempK) != nTraj ||
		len(runResp.OvenTrajectory.ActualTcdTempK) != nTraj || len(runResp.OvenTrajectory.ActualFidTempK) != nTraj {
		t.Fatalf("expected 301 oven_trajectory points across all columns, got time=%d", nTraj)
	}
	if runResp.OvenTrajectory.TimeS[0] != 0.0 || runResp.OvenTrajectory.TimeS[300] != 300.0 {
		t.Fatalf("unexpected oven_trajectory bounds: first=%.3f last=%.3f", runResp.OvenTrajectory.TimeS[0], runResp.OvenTrajectory.TimeS[300])
	}

	// Persisted GET run returns metadata/events/metrics/peaks_summary and ListRuns works on single-conn pool.
	got, err := svc.GetRun(ctx, runResp.ID)
	if err != nil || got.ID != runResp.ID || got.Status != StateReady {
		t.Fatalf("GetRun failed: %+v err=%v", got, err)
	}
	list, err := svc.ListRuns(ctx, 10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListRuns failed: len=%d err=%v", len(list), err)
	}

	// Idempotent abort on completed run returns current state without error.
	aborted, err := svc.AbortRun(ctx, runResp.ID)
	if err != nil || aborted.Status != StateReady {
		t.Fatalf("expected idempotent abort on READY run, got %+v err=%v", aborted, err)
	}
}

func TestInstrumentBoundariesAndAbort(t *testing.T) {
	ctx := context.Background()
	db := openTestSQLite(t)
	repo := NewSQLiteRepository(db)
	svc := NewService(repo, &stubProgSim{res: simulation.ProgrammedPreviewResult{TotalProgramDurationS: 60}}, nil)

	// 1. Kp <= 0 rejected
	badKp := DefaultInstrumentConfig()
	badKp.Oven.PidKp = 0
	if _, err := svc.UpsertConfig(ctx, badKp); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "比例增益") {
		t.Fatalf("expected ErrInvalidInput for Kp <= 0, got %v", err)
	}

	// 1b. Invalid pressure mode & FLOW mode TargetMassFlowKgS <= 0 rejected
	badMode := DefaultInstrumentConfig()
	badMode.Pressure.Mode = "UNKNOWN"
	if _, err := svc.UpsertConfig(ctx, badMode); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "PRESSURE 或 FLOW") {
		t.Fatalf("expected ErrInvalidInput for invalid pressure mode, got %v", err)
	}
	badFlow := DefaultInstrumentConfig()
	badFlow.Pressure.Mode = PressureModeFlow
	badFlow.Pressure.TargetMassFlowKgS = 0
	if _, err := svc.UpsertConfig(ctx, badFlow); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "目标质量流量") {
		t.Fatalf("expected ErrInvalidInput for FLOW TargetMassFlowKgS <= 0, got %v", err)
	}

	// 1c. FLOW mode skips pressure readiness check even when current_pa is far from setpoint_pa
	flowCfg := DefaultInstrumentConfig()
	flowCfg.Pressure.Mode = PressureModeFlow
	flowCfg.Pressure.TargetMassFlowKgS = 2.0e-9
	flowCfg.Pressure.CurrentPa = 101325.0
	flowCfg.Pressure.SetpointPa = 250000.0
	if _, err := svc.StartRun(ctx, StartRunRequest{Instrument: &flowCfg, Simulation: sampleProgrammedInput()}); err != nil {
		t.Fatalf("expected FLOW mode StartRun to pass readiness check despite pressure deviation, got %v", err)
	}

	// 2. Switching valve BYPASS rejected on StartRun
	bypassCfg := DefaultInstrumentConfig()
	bypassCfg.SwitchingValve = SwitchBypass
	if _, err := svc.StartRun(ctx, StartRunRequest{Instrument: &bypassCfg, Simulation: sampleProgrammedInput()}); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "BYPASS") {
		t.Fatalf("expected BYPASS rejection, got %v", err)
	}

	// 3. Detector disabled rejected on StartRun
	detOffCfg := DefaultInstrumentConfig()
	detOffCfg.TCD.Enabled = false
	if _, err := svc.StartRun(ctx, StartRunRequest{Instrument: &detOffCfg, Simulation: sampleProgrammedInput()}); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "TCD 检测器未开启") {
		t.Fatalf("expected disabled TCD rejection, got %v", err)
	}

	// 4. Unknown run ID -> ErrNotFound
	if _, err := svc.GetRun(ctx, "irun-unknown"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown run, got %v", err)
	}

	// 5. Abort an in-progress RUNNING record directly persisted in DB
	cfg := DefaultInstrumentConfig()
	if _, err := svc.UpsertConfig(ctx, cfg); err != nil {
		t.Fatalf("UpsertConfig failed: %v", err)
	}
	inProg := RunRecord{
		ID:           "irun-running-1",
		InstrumentID: cfg.ID,
		Status:       StateRunning,
		TempProgram:  sampleProgrammedInput().TemperatureProg,
		Events:       []RunEvent{{Seq: 1, SimTimeS: 0, RecordedAt: "2026-12-01T00:00:00Z", Event: StateRunning, Detail: "running"}},
		CreatedAt:    "2026-12-01T00:00:00Z",
	}
	if err := repo.SaveRun(ctx, inProg); err != nil {
		t.Fatalf("SaveRun failed: %v", err)
	}
	aborted, err := svc.AbortRun(ctx, inProg.ID)
	if err != nil || aborted.Status != StateAborted || len(aborted.Events) != 2 {
		t.Fatalf("expected ABORTED status with 2 events, got %+v err=%v", aborted, err)
	}
	// Second abort is idempotent
	aborted2, err := svc.AbortRun(ctx, inProg.ID)
	if err != nil || aborted2.Status != StateAborted || len(aborted2.Events) != 2 {
		t.Fatalf("expected idempotent second abort, got %+v err=%v", aborted2, err)
	}

	// 6. Failed run leaves no half-rows (invalid simulation error -> 0 new rows)
	var cntBefore int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM instrument_runs`).Scan(&cntBefore); err != nil {
		t.Fatalf("count instrument_runs before failed StartRun: %v", err)
	}
	failSvc := NewService(repo, &stubProgSim{err: simulation.ErrInvalidInput}, nil)
	if _, err := failSvc.StartRun(ctx, StartRunRequest{Simulation: sampleProgrammedInput()}); err == nil {
		t.Fatalf("expected error from failing simulation")
	}
	var cnt int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM instrument_runs`).Scan(&cnt); err != nil || cnt != cntBefore {
		t.Fatalf("expected run row count unchanged after failed StartRun, before=%d after=%d err=%v", cntBefore, cnt, err)
	}
}
