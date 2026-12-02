package instrument

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
	_ "modernc.org/sqlite"
)

func openP64TestSQLite(t *testing.T) *sql.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test_p64.db")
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
);
CREATE TABLE run_results (
	run_id TEXT PRIMARY KEY REFERENCES instrument_runs(id) ON DELETE CASCADE,
	result_json TEXT NOT NULL,
	created_at TEXT NOT NULL
);`
	if _, err := db.Exec(ddl); err != nil {
		t.Fatalf("create tables failed: %v", err)
	}
	return db
}

// Reference Case 1: ProgramTracker stepper equivalence vs SimulateProgramTrackingWithTrajectory (< 1e-9).
func TestProgramTrackerEquivalence(t *testing.T) {
	cfg := DefaultInstrumentConfig()
	prog := sampleProgrammedInput().TemperatureProg
	totalDurS, err := prog.ComputeTotalDuration()
	if err != nil {
		t.Fatalf("ComputeTotalDuration failed: %v", err)
	}

	refTraj, refMet, refT, refP := SimulateProgramTrackingWithTrajectory(
		cfg.Oven, cfg.Pressure, cfg.TCD, cfg.FID, nil, prog, totalDurS, prog.InitialTempK,
	)

	tr := NewProgramTracker(cfg.Oven, cfg.Pressure, cfg.TCD, cfg.FID, nil, prog, totalDurS, prog.InitialTempK)
	for !tr.Step() {
	}
	gotTraj, gotMet, gotT, gotP := tr.Result()

	if len(gotTraj) != len(refTraj) {
		t.Fatalf("traj length mismatch: got=%d want=%d", len(gotTraj), len(refTraj))
	}
	for i := range refTraj {
		if math.Abs(gotTraj[i].ActualTempK-refTraj[i].ActualTempK) > 1e-9 ||
			math.Abs(gotTraj[i].PressurePa-refTraj[i].PressurePa) > 1e-9 {
			t.Fatalf("point %d mismatch: got=%+v want=%+v", i, gotTraj[i], refTraj[i])
		}
	}
	if math.Abs(gotMet.MaxTempDeviationK-refMet.MaxTempDeviationK) > 1e-9 ||
		math.Abs(gotMet.RmseTempDeviationK-refMet.RmseTempDeviationK) > 1e-9 ||
		math.Abs(gotMet.SettlingTimeS-refMet.SettlingTimeS) > 1e-9 ||
		math.Abs(gotT-refT) > 1e-9 || math.Abs(gotP-refP) > 1e-9 {
		t.Fatalf("metrics/final mismatch: got=(%+v, %v, %v) want=(%+v, %v, %v)", gotMet, gotT, gotP, refMet, refT, refP)
	}
}

// Reference Case 2: Async lifecycle at timeScale=600, parity with sync StartRun (< 1e-9), and 409/400/404 contracts.
func TestAsyncRunLifecycleAndContracts(t *testing.T) {
	ctx := context.Background()
	db := openP64TestSQLite(t)
	repo := NewSQLiteRepository(db)

	stub := &stubProgSim{
		res: simulation.ProgrammedPreviewResult{
			DetectorType:          simulation.DetectorTCD,
			ResponseUnit:          "mol/mol",
			TotalProgramDurationS: 300.0,
			TimeS:                 []float64{0.0, 0.5, 1.0},
			Response:              []float64{0.0, 0.25, 0.0},
			Components: []simulation.ProgrammedComponentResult{
				{Name: "Methane", RetentionTimeS: 142.5, IntegratedArea: 0.02},
			},
		},
	}
	svc := NewService(repo, stub, nil)
	if _, err := svc.UpsertConfig(ctx, DefaultInstrumentConfig()); err != nil {
		t.Fatalf("UpsertConfig failed: %v", err)
	}

	// Sync baseline
	syncResp, err := svc.StartRun(ctx, StartRunRequest{Simulation: sampleProgrammedInput()})
	if err != nil {
		t.Fatalf("sync StartRun failed: %v", err)
	}

	// Invalid time_scale rejected -> ErrInvalidInput
	for _, badTS := range []float64{0, -1, math.NaN(), 3601} {
		ts := badTS
		if _, err := svc.StartRunAsync(ctx, StartRunRequest{TimeScale: &ts, Simulation: sampleProgrammedInput()}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for time_scale=%v, got %v", badTS, err)
		}
	}

	// Reset instrument config so async run starts from identical initial temperature/pressure as sync baseline.
	if _, err := svc.UpsertConfig(ctx, DefaultInstrumentConfig()); err != nil {
		t.Fatalf("reset UpsertConfig failed: %v", err)
	}

	// Start async at timeScale=600
	ts600 := 600.0
	asyncResp, err := svc.StartRunAsync(ctx, StartRunRequest{
		TimeScale:  &ts600,
		Simulation: sampleProgrammedInput(),
	})
	if err != nil {
		t.Fatalf("StartRunAsync failed: %v", err)
	}
	if asyncResp.Status != StateRunning || asyncResp.TimeScale != 600.0 || asyncResp.EstimatedDurationS <= 0 {
		t.Fatalf("unexpected 202 payload: %+v", asyncResp)
	}

	// Poll until READY (with timeout)
	deadline := time.Now().Add(10 * time.Second)
	var finalRec RunRecord
	for time.Now().Before(deadline) {
		rec, err := svc.GetRun(ctx, asyncResp.ID)
		if err != nil {
			t.Fatalf("GetRun failed: %v", err)
		}
		if rec.Status == StateReady {
			finalRec = rec
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if finalRec.Status != StateReady {
		t.Fatalf("async run did not reach READY before timeout, last=%+v", finalRec)
	}

	// GET /result returns 200 and matches sync StartRun within 1e-9
	resPayload, err := svc.GetRunResult(ctx, asyncResp.ID)
	if err != nil {
		t.Fatalf("GetRunResult failed: %v", err)
	}
	if len(resPayload.TimeS) != len(syncResp.TimeS) || len(resPayload.OvenTrajectory.TimeS) != len(syncResp.OvenTrajectory.TimeS) {
		t.Fatalf("result array length mismatch vs sync StartRun")
	}
	if math.Abs(resPayload.Metrics.MaxTempDeviationK-syncResp.Metrics.MaxTempDeviationK) > 1e-9 {
		t.Fatalf("metrics mismatch vs sync StartRun: got=%v want=%v", resPayload.Metrics.MaxTempDeviationK, syncResp.Metrics.MaxTempDeviationK)
	}

	// Unknown ID on GetRunResult -> ErrNotFound
	if _, err := svc.GetRunResult(ctx, "irun-does-not-exist"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown id result, got %v", err)
	}
}

func TestAsyncAbortBusyAndRestartRecovery(t *testing.T) {
	ctx := context.Background()
	db := openP64TestSQLite(t)
	repo := NewSQLiteRepository(db)
	stub := &stubProgSim{res: simulation.ProgrammedPreviewResult{TotalProgramDurationS: 300.0}}
	svc := NewService(repo, stub, nil)
	if _, err := svc.UpsertConfig(ctx, DefaultInstrumentConfig()); err != nil {
		t.Fatalf("UpsertConfig failed: %v", err)
	}

	// 1. Start at timeScale=1 -> busy 409 on second start, RUNNING_NOT_COMPLETE on /result, then abort
	ts1 := 1.0
	resp, err := svc.StartRunAsync(ctx, StartRunRequest{TimeScale: &ts1, Simulation: sampleProgrammedInput()})
	if err != nil {
		t.Fatalf("StartRunAsync failed: %v", err)
	}

	if _, err := svc.StartRunAsync(ctx, StartRunRequest{TimeScale: &ts1, Simulation: sampleProgrammedInput()}); !errors.Is(err, ErrInstrumentBusy) {
		t.Fatalf("expected ErrInstrumentBusy while running, got %v", err)
	}
	if _, err := svc.GetRunResult(ctx, resp.ID); !errors.Is(err, ErrRunningNotComplete) {
		t.Fatalf("expected ErrRunningNotComplete while running, got %v", err)
	}

	time.Sleep(1500 * time.Millisecond)
	aborted, err := svc.AbortRun(ctx, resp.ID)
	if err != nil || aborted.Status != StateAborted {
		t.Fatalf("expected ABORTED after abort, got %+v err=%v", aborted, err)
	}
	// Idempotent second abort
	aborted2, err := svc.AbortRun(ctx, resp.ID)
	if err != nil || aborted2.Status != StateAborted {
		t.Fatalf("expected idempotent second abort, got %+v err=%v", aborted2, err)
	}
	// Result on ABORTED -> ErrRunNotComplete
	if _, err := svc.GetRunResult(ctx, resp.ID); !errors.Is(err, ErrRunNotComplete) {
		t.Fatalf("expected ErrRunNotComplete on ABORTED run, got %v", err)
	}

	// 2. Restart consistency: insert a stale RUNNING row and recover on startup
	stale := RunRecord{
		ID:           "irun-stale-restart",
		InstrumentID: DefaultInstrumentConfigID,
		Status:       StateRunning,
		TempProgram:  sampleProgrammedInput().TemperatureProg,
		Events:       []RunEvent{{Seq: 1, SimTimeS: 0, RecordedAt: "2026-12-01T00:00:00Z", Event: StateRunning, Detail: "running"}},
		CreatedAt:    "2026-12-01T00:00:00Z",
	}
	if err := repo.SaveRun(ctx, stale); err != nil {
		t.Fatalf("SaveRun stale failed: %v", err)
	}

	svcAfterRestart := NewService(repo, stub, nil)
	nRec, err := svcAfterRestart.RecoverInterruptedRuns(ctx)
	if err != nil || nRec != 1 {
		t.Fatalf("expected 1 recovered run, got %d err=%v", nRec, err)
	}
	gotStale, err := svcAfterRestart.GetRun(ctx, stale.ID)
	if err != nil || gotStale.Status != StateAborted {
		t.Fatalf("expected stale run marked ABORTED, got %+v err=%v", gotStale, err)
	}
	lastEv := gotStale.Events[len(gotStale.Events)-1]
	if !strings.Contains(lastEv.Detail, "服务重启") {
		t.Fatalf("expected restart recovery event detail, got %q", lastEv.Detail)
	}
}
