package instrument

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
)

// ProgrammedPreviewRunner abstracts simulation.Service.ProgrammedPreview and coupled entry.
type ProgrammedPreviewRunner interface {
	ProgrammedPreview(ctx context.Context, in simulation.ProgrammedPreviewInput, colChecker simulation.ColumnConstraintChecker) (simulation.ProgrammedPreviewResult, error)
	ProgrammedPreviewWithTrajectory(ctx context.Context, in simulation.ProgrammedPreviewInput, traj []simulation.TrajectoryPoint, colChecker simulation.ColumnConstraintChecker) (simulation.ProgrammedPreviewResult, error)
}

type activeRunState struct {
	mu           sync.RWMutex
	runID        string
	instrumentID string
	injectTimeS  float64
	totalDurS    float64
	simTimeS     float64
	phase        string
	tempK        float64
	pressPa      float64
	tcdTempK     float64
	fidTempK     float64
	abortCh      chan struct{}
	abortOnce    sync.Once
	doneCh       chan struct{}
}

func (a *activeRunState) snapshotProgress() RunProgress {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return RunProgress{
		SimulatedTimeS:  a.simTimeS,
		TotalDurationS:  a.totalDurS,
		Phase:           a.phase,
		CurrentTempK:    a.tempK,
		CurrentPressPa:  a.pressPa,
		CurrentTcdTempK: a.tcdTempK,
		CurrentFidTempK: a.fidTempK,
	}
}

func (a *activeRunState) signalAbort() {
	a.abortOnce.Do(func() {
		close(a.abortCh)
	})
}

// Service manages the virtual GC configuration, readiness checks, and sync/async run lifecycle.
type Service struct {
	mu         sync.RWMutex
	cfg        VirtualInstrumentConfig
	activeRun  *activeRunState
	repo       Repository
	sim        ProgrammedPreviewRunner
	colChecker simulation.ColumnConstraintChecker
}

func NewService(repo Repository, sim ProgrammedPreviewRunner, colChecker simulation.ColumnConstraintChecker) *Service {
	return &Service{
		cfg:        DefaultInstrumentConfig(),
		repo:       repo,
		sim:        sim,
		colChecker: colChecker,
	}
}

// RecoverInterruptedRuns marks any persisted RUNNING rows as ABORTED on service startup.
func (s *Service) RecoverInterruptedRuns(ctx context.Context) (int, error) {
	if s.repo == nil {
		return 0, nil
	}
	return s.repo.RecoverInterruptedRuns(ctx, time.Now().UTC().Format(time.RFC3339Nano))
}

func (s *Service) UpsertConfig(ctx context.Context, in VirtualInstrumentConfig) (InstrumentStatusSnapshot, error) {
	in.ApplyDefaults()
	if err := in.Validate(); err != nil {
		return InstrumentStatusSnapshot{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if s.repo != nil {
		if err := s.repo.UpsertInstrument(ctx, in, now); err != nil {
			return InstrumentStatusSnapshot{}, err
		}
	}
	s.mu.Lock()
	s.cfg = in
	s.mu.Unlock()
	return in.Snapshot(), nil
}

func (s *Service) GetStatus(ctx context.Context) (InstrumentStatusSnapshot, error) {
	s.mu.RLock()
	cfg := s.cfg
	act := s.activeRun
	s.mu.RUnlock()

	if act != nil {
		prog := act.snapshotProgress()
		snap := cfg.Snapshot()
		snap.State = StateRunning
		snap.OvenTempK = prog.CurrentTempK
		snap.PressurePa = prog.CurrentPressPa
		snap.TCD.CurrentTempK = prog.CurrentTcdTempK
		snap.FID.CurrentTempK = prog.CurrentFidTempK
		snap.Ready = false
		return snap, nil
	}

	if s.repo != nil {
		if stored, err := s.repo.GetInstrument(ctx, cfg.ID); err == nil {
			cfg = stored
		} else if !errors.Is(err, ErrNotFound) {
			return InstrumentStatusSnapshot{}, err
		}
	}
	return cfg.Snapshot(), nil
}

func (s *Service) prepareRunInputs(req StartRunRequest) (VirtualInstrumentConfig, float64, float64, float64, float64, *FlowContext, error) {
	if s.sim == nil {
		return VirtualInstrumentConfig{}, 0, 0, 0, 0, nil, errors.New("simulation service is not configured")
	}

	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	if req.Instrument != nil {
		cfg = *req.Instrument
	}
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return VirtualInstrumentConfig{}, 0, 0, 0, 0, nil, err
	}

	injectTimeS := DefaultInjectTimeS
	if req.InjectTimeS != nil {
		if math.IsNaN(*req.InjectTimeS) || math.IsInf(*req.InjectTimeS, 0) || *req.InjectTimeS <= 0 {
			return VirtualInstrumentConfig{}, 0, 0, 0, 0, nil, invalidFmt(
				"进样保持时间 inject_time_s 必须为有限正数",
				"零或负进样时间无法完成定量环切入载气流路动作",
				"> 0 s 的有限正数（默认 1.0 s）",
			)
		}
		injectTimeS = *req.InjectTimeS
	}

	timeScale := DefaultTimeScale
	if req.TimeScale != nil {
		ts := *req.TimeScale
		if math.IsNaN(ts) || math.IsInf(ts, 0) || ts <= 0 || ts > MaxTimeScale {
			return VirtualInstrumentConfig{}, 0, 0, 0, 0, nil, invalidFmt(
				"时间倍率 time_scale 超出有效范围",
				"非正、非有限或过大的时间倍率会导致墙钟 pacing 异常或溢出",
				"0 < time_scale <= 3600 的有限正数（默认 1.0）",
			)
		}
		timeScale = ts
	}

	standbyTempK := req.Simulation.TemperatureProg.InitialTempK
	if req.StandbyTempK != nil {
		if math.IsNaN(*req.StandbyTempK) || math.IsInf(*req.StandbyTempK, 0) || *req.StandbyTempK <= 0 {
			return VirtualInstrumentConfig{}, 0, 0, 0, 0, nil, invalidFmt(
				"待机温度 standby_temp_k 必须为有限正数",
				"绝对温度不能为零或负",
				"> 0 K 的有限正数",
			)
		}
		standbyTempK = *req.StandbyTempK
	}

	// Pre-start readiness check (all 5 conditions required).
	if reasons := cfg.CheckReadiness(req.Simulation.Detector.Type); len(reasons) > 0 {
		return VirtualInstrumentConfig{}, 0, 0, 0, 0, nil, fmt.Errorf("%w: 仪器启动前就绪检查未通过：%s", ErrInvalidInput, strings.Join(reasons, "；"))
	}

	totalDurS, err := req.Simulation.TemperatureProg.ComputeTotalDuration()
	if err != nil {
		if errors.Is(err, simulation.ErrInvalidInput) {
			return VirtualInstrumentConfig{}, 0, 0, 0, 0, nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		return VirtualInstrumentConfig{}, 0, 0, 0, 0, nil, err
	}

	var flowCtx *FlowContext
	if cfg.Pressure.Mode == PressureModeFlow {
		po := 101325.0
		if req.Simulation.OutletPressurePa != nil {
			po = *req.Simulation.OutletPressurePa
		}
		etaRef := 2.30e-5
		if req.Simulation.RefViscosityPaS != nil {
			etaRef = *req.Simulation.RefViscosityPaS
		}
		refTempK := req.Simulation.TemperatureProg.InitialTempK
		if req.Simulation.Carrier.ColumnTemperatureK > 0 {
			refTempK = req.Simulation.Carrier.ColumnTemperatureK
		}
		flowCtx = &FlowContext{
			ColumnLengthM:   req.Simulation.Column.ColumnLengthM,
			InnerDiameterM:  req.Simulation.Column.InnerDiameterM,
			OutletPressPa:   po,
			MolarMassKgMol:  req.Simulation.Carrier.MolarMassKgMol,
			RefTempK:        refTempK,
			RefViscosityPaS: etaRef,
		}
	}

	return cfg, injectTimeS, timeScale, standbyTempK, totalDurS, flowCtx, nil
}

func buildCoupledTrajectories(
	cfg VirtualInstrumentConfig,
	reqSim simulation.ProgrammedPreviewInput,
	stepPts []OvenStepPoint,
) (simulation.ProgrammedPreviewInput, []simulation.TrajectoryPoint, OvenTrajectory) {
	detType := strings.ToUpper(strings.TrimSpace(reqSim.Detector.Type))
	simIn := reqSim
	if detType == "TCD" {
		tcdSet := cfg.TCD.SetpointTempK
		simIn.DetectorSetpointTempK = &tcdSet
	} else if detType == "FID" {
		fidSet := cfg.FID.SetpointTempK
		simIn.DetectorSetpointTempK = &fidSet
	}

	simTraj := make([]simulation.TrajectoryPoint, len(stepPts))
	ovenTraj := OvenTrajectory{
		TimeS:            make([]float64, len(stepPts)),
		SetpointTempK:    make([]float64, len(stepPts)),
		ActualTempK:      make([]float64, len(stepPts)),
		ActualPressurePa: make([]float64, len(stepPts)),
		ActualTcdTempK:   make([]float64, len(stepPts)),
		ActualFidTempK:   make([]float64, len(stepPts)),
	}
	for i, pt := range stepPts {
		detTemp := pt.TcdTempK
		if detType == "FID" {
			detTemp = pt.FidTempK
		}
		simTraj[i] = simulation.TrajectoryPoint{
			TimeS:         pt.TimeS,
			TempK:         pt.ActualTempK,
			PressurePa:    pt.PressurePa,
			DetectorTempK: detTemp,
		}
		ovenTraj.TimeS[i] = pt.TimeS
		ovenTraj.SetpointTempK[i] = pt.SetpointK
		ovenTraj.ActualTempK[i] = pt.ActualTempK
		ovenTraj.ActualPressurePa[i] = pt.PressurePa
		ovenTraj.ActualTcdTempK[i] = pt.TcdTempK
		ovenTraj.ActualFidTempK[i] = pt.FidTempK
	}
	return simIn, simTraj, ovenTraj
}

// StartRun executes a synchronous fast-compute coupled run (retained for tests and fast-compute path).
func (s *Service) StartRun(ctx context.Context, req StartRunRequest) (StartRunResponse, error) {
	cfg, injectTimeS, _, standbyTempK, totalDurS, flowCtx, err := s.prepareRunInputs(req)
	if err != nil {
		return StartRunResponse{}, err
	}

	// Single pass: simulate actual oven PID + inlet pressure (PRESSURE or FLOW) + enabled detector thermal trajectories.
	stepPts, metrics, finalTempK, finalPressPa := SimulateProgramTrackingWithTrajectory(
		cfg.Oven, cfg.Pressure, cfg.TCD, cfg.FID, flowCtx,
		req.Simulation.TemperatureProg, totalDurS, standbyTempK,
	)

	simIn, simTraj, ovenTraj := buildCoupledTrajectories(cfg, req.Simulation, stepPts)
	// Coupled separation along actual PID oven temperature & inlet pressure trajectory.
	simRes, err := s.sim.ProgrammedPreviewWithTrajectory(ctx, simIn, simTraj, s.colChecker)
	if err != nil {
		if errors.Is(err, simulation.ErrInvalidInput) {
			return StartRunResponse{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		return StartRunResponse{}, err
	}

	runID := generateRunID()
	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	events := []RunEvent{
		{Seq: 1, SimTimeS: 0.0, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano), Event: StateReady, Detail: "启动前就绪检查通过（炉温、压力、检测器、进样阀 LOAD、切换阀 NORMAL）"},
		{Seq: 2, SimTimeS: 0.0, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano), Event: StateInject, Detail: fmt.Sprintf("进样阀切换至 INJECT，保持 %.3f s 后回位 LOAD", injectTimeS)},
		{Seq: 3, SimTimeS: injectTimeS, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano), Event: StateRunning, Detail: fmt.Sprintf("按 PID 实际炉温与压力轨迹运行分离（耦合模式，总程序时长 %.3f s，快算模式）", simRes.TotalProgramDurationS)},
		{Seq: 4, SimTimeS: injectTimeS + simRes.TotalProgramDurationS, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano), Event: StateCooling, Detail: fmt.Sprintf("加热关闭，降温至待机温度 %.2f K（耗时 %.3f s）", standbyTempK, metrics.CoolingDurationS)},
		{Seq: 5, SimTimeS: injectTimeS + simRes.TotalProgramDurationS + metrics.CoolingDurationS, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano), Event: StateReady, Detail: fmt.Sprintf("降温完成（当前炉温 %.2f K，实际压力 %.1f Pa），回到就绪态", finalTempK, finalPressPa)},
	}

	rec := RunRecord{
		ID:           runID,
		InstrumentID: cfg.ID,
		Status:       StateReady,
		TempProgram:  req.Simulation.TemperatureProg,
		Metrics:      metrics,
		PeaksSummary: simRes.Components,
		Events:       events,
		CreatedAt:    createdAt,
	}

	if s.repo != nil {
		if err := s.repo.UpsertInstrument(ctx, cfg, createdAt); err != nil {
			return StartRunResponse{}, err
		}
		if err := s.repo.SaveRun(ctx, rec); err != nil {
			return StartRunResponse{}, err
		}
	}

	// Update in-memory instrument state to safe READY position.
	cfg.Oven.CurrentTempK = finalTempK
	cfg.Pressure.CurrentPa = finalPressPa
	cfg.InjectionValve = ValveLoad
	cfg.SwitchingValve = SwitchNormal
	s.mu.Lock()
	s.cfg = cfg
	if s.repo != nil {
		_ = s.repo.UpsertInstrument(ctx, cfg, time.Now().UTC().Format(time.RFC3339Nano))
	}
	s.mu.Unlock()

	return StartRunResponse{
		RunRecord:      rec,
		DetectorType:   simRes.DetectorType,
		ResponseUnit:   simRes.ResponseUnit,
		TimeS:          simRes.TimeS,
		Response:       simRes.Response,
		OvenTrajectory: ovenTraj,
	}, nil
}

// StartRunAsync validates inputs, enforces single active run, persists initial RUNNING state,
// and launches wall-clock paced stepping in a background goroutine.
func (s *Service) StartRunAsync(ctx context.Context, req StartRunRequest) (StartRunAsyncResponse, error) {
	cfg, injectTimeS, timeScale, standbyTempK, totalDurS, flowCtx, err := s.prepareRunInputs(req)
	if err != nil {
		return StartRunAsyncResponse{}, err
	}

	// Pure-compute fast pass to estimate cooling duration for estimated_duration_s.
	_, estMetrics, _, _ := SimulateProgramTrackingWithTrajectory(
		cfg.Oven, cfg.Pressure, cfg.TCD, cfg.FID, flowCtx,
		req.Simulation.TemperatureProg, totalDurS, standbyTempK,
	)
	estWallS := (injectTimeS + totalDurS + estMetrics.CoolingDurationS) / timeScale

	s.mu.Lock()
	if s.activeRun != nil {
		busyID := s.activeRun.runID
		s.mu.Unlock()
		return StartRunAsyncResponse{}, fmt.Errorf("%w: 仪器当前已有运行正在执行（id=%s）：同一台虚拟 GC 同时只允许执行一个运行周期；正确范围：等待当前运行完成或先调用 abort 中止", ErrInstrumentBusy, busyID)
	}

	runID := generateRunID()
	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	initEvents := []RunEvent{
		{Seq: 1, SimTimeS: 0.0, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano), Event: StateReady, Detail: "启动前就绪检查通过（炉温、压力、检测器、进样阀 LOAD、切换阀 NORMAL）"},
		{Seq: 2, SimTimeS: 0.0, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano), Event: StateInject, Detail: fmt.Sprintf("进样阀切换至 INJECT，保持 %.3f s 后回位 LOAD", injectTimeS)},
		{Seq: 3, SimTimeS: injectTimeS, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano), Event: StateRunning, Detail: fmt.Sprintf("实时同步运行启动（耦合模式，time_scale=%.3g，总程序时长 %.3f s）", timeScale, totalDurS)},
	}
	initRec := RunRecord{
		ID:           runID,
		InstrumentID: cfg.ID,
		Status:       StateRunning,
		TempProgram:  req.Simulation.TemperatureProg,
		Events:       initEvents,
		CreatedAt:    createdAt,
	}

	if s.repo != nil {
		if err := s.repo.UpsertInstrument(ctx, cfg, createdAt); err != nil {
			s.mu.Unlock()
			return StartRunAsyncResponse{}, err
		}
		if err := s.repo.SaveRun(ctx, initRec); err != nil {
			s.mu.Unlock()
			return StartRunAsyncResponse{}, err
		}
	}

	act := &activeRunState{
		runID:        runID,
		instrumentID: cfg.ID,
		injectTimeS:  injectTimeS,
		totalDurS:    totalDurS,
		simTimeS:     0,
		phase:        StateInject,
		tempK:        cfg.Oven.CurrentTempK,
		pressPa:      cfg.Pressure.CurrentPa,
		tcdTempK:     cfg.TCD.CurrentTempK,
		fidTempK:     cfg.FID.CurrentTempK,
		abortCh:      make(chan struct{}),
		doneCh:       make(chan struct{}),
	}
	s.activeRun = act
	s.mu.Unlock()

	go s.runPacedLoop(act, cfg, req.Simulation, flowCtx, injectTimeS, timeScale, standbyTempK, totalDurS, createdAt, initEvents)

	return StartRunAsyncResponse{
		ID:                 runID,
		InstrumentID:       cfg.ID,
		Status:             StateRunning,
		TimeScale:          timeScale,
		EstimatedDurationS: estWallS,
	}, nil
}

func (s *Service) runPacedLoop(
	act *activeRunState,
	cfg VirtualInstrumentConfig,
	reqSim simulation.ProgrammedPreviewInput,
	flowCtx *FlowContext,
	injectTimeS, timeScale, standbyTempK, totalDurS float64,
	createdAt string,
	initEvents []RunEvent,
) {
	defer close(act.doneCh)
	defer func() {
		s.mu.Lock()
		if s.activeRun == act {
			s.activeRun = nil
		}
		s.mu.Unlock()
	}()

	dt := cfg.Oven.DtS
	if dt <= 0 {
		dt = DefaultOvenDtS
	}
	interval := time.Duration((dt / timeScale) * float64(time.Second))
	if interval < time.Millisecond {
		interval = time.Millisecond
	}

	tracker := NewProgramTracker(cfg.Oven, cfg.Pressure, cfg.TCD, cfg.FID, flowCtx, reqSim.TemperatureProg, totalDurS, standbyTempK)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	bgCtx := context.Background()
	for {
		select {
		case <-act.abortCh:
			s.finalizeAbort(bgCtx, act, cfg)
			return
		case <-ticker.C:
			done := tracker.Step()
			progT, tK, pPa, tcdK, fidK := tracker.CurrentState()
			simT := injectTimeS + progT
			phase := StateRunning
			if simT < injectTimeS {
				phase = StateInject
			} else if simT >= injectTimeS+totalDurS {
				phase = StateCooling
			}
			act.mu.Lock()
			act.simTimeS = simT
			act.phase = phase
			act.tempK = tK
			act.pressPa = pPa
			act.tcdTempK = tcdK
			act.fidTempK = fidK
			act.mu.Unlock()

			if done {
				stepPts, metrics, finalTempK, finalPressPa := tracker.Result()
				simIn, simTraj, ovenTraj := buildCoupledTrajectories(cfg, reqSim, stepPts)
				simRes, err := s.sim.ProgrammedPreviewWithTrajectory(bgCtx, simIn, simTraj, s.colChecker)
				if err != nil {
					s.finalizeAbortWithDetail(bgCtx, act, cfg, fmt.Sprintf("耦合色谱计算失败，运行已中止：%v", err))
					return
				}

				events := append([]RunEvent{}, initEvents...)
				events = append(events,
					RunEvent{
						Seq:        len(events) + 1,
						SimTimeS:   injectTimeS + totalDurS,
						RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
						Event:      StateCooling,
						Detail:     fmt.Sprintf("加热关闭，降温至待机温度 %.2f K（耗时 %.3f s）", standbyTempK, metrics.CoolingDurationS),
					},
					RunEvent{
						Seq:        len(events) + 2,
						SimTimeS:   injectTimeS + totalDurS + metrics.CoolingDurationS,
						RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
						Event:      StateReady,
						Detail:     fmt.Sprintf("降温完成（当前炉温 %.2f K，实际压力 %.1f Pa），回到就绪态", finalTempK, finalPressPa),
					},
				)

				rec := RunRecord{
					ID:           act.runID,
					InstrumentID: cfg.ID,
					Status:       StateReady,
					TempProgram:  reqSim.TemperatureProg,
					Metrics:      metrics,
					PeaksSummary: simRes.Components,
					Events:       events,
					CreatedAt:    createdAt,
				}
				payload := RunResultPayload{
					RunID:          act.runID,
					DetectorType:   simRes.DetectorType,
					ResponseUnit:   simRes.ResponseUnit,
					TimeS:          simRes.TimeS,
					Response:       simRes.Response,
					OvenTrajectory: ovenTraj,
					Metrics:        metrics,
					PeaksSummary:   simRes.Components,
				}

				if s.repo != nil {
					_ = s.repo.CompleteRun(bgCtx, rec, payload)
				}

				cfg.Oven.CurrentTempK = finalTempK
				cfg.Pressure.CurrentPa = finalPressPa
				cfg.InjectionValve = ValveLoad
				cfg.SwitchingValve = SwitchNormal
				s.mu.Lock()
				s.cfg = cfg
				if s.repo != nil {
					_ = s.repo.UpsertInstrument(bgCtx, cfg, time.Now().UTC().Format(time.RFC3339Nano))
				}
				s.mu.Unlock()
				return
			}
		}
	}
}

func (s *Service) finalizeAbort(ctx context.Context, act *activeRunState, cfg VirtualInstrumentConfig) {
	s.finalizeAbortWithDetail(ctx, act, cfg, "运行已中止：加热关闭，进样阀回 LOAD，切换阀回 NORMAL")
}

func (s *Service) finalizeAbortWithDetail(ctx context.Context, act *activeRunState, cfg VirtualInstrumentConfig, detail string) {
	prog := act.snapshotProgress()
	cfg.InjectionValve = ValveLoad
	cfg.SwitchingValve = SwitchNormal
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()

	if s.repo != nil {
		ev := RunEvent{
			SimTimeS:   prog.SimulatedTimeS,
			RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
			Event:      StateAborted,
			Detail:     detail,
		}
		_, _ = s.repo.AbortRun(ctx, act.runID, ev)
		_ = s.repo.UpsertInstrument(ctx, cfg, time.Now().UTC().Format(time.RFC3339Nano))
	}
}

func (s *Service) GetRun(ctx context.Context, runID string) (RunRecord, error) {
	if strings.TrimSpace(runID) == "" {
		return RunRecord{}, invalidFmt("运行编号 id 不能为空", "缺少目标运行编号无法查询运行记录", "非空运行编号")
	}
	if s.repo == nil {
		return RunRecord{}, ErrNotFound
	}
	rec, err := s.repo.GetRunByID(ctx, runID)
	if err != nil {
		return RunRecord{}, err
	}
	s.mu.RLock()
	act := s.activeRun
	s.mu.RUnlock()
	if act != nil && act.runID == rec.ID && rec.Status == StateRunning {
		p := act.snapshotProgress()
		rec.Progress = &p
	}
	return rec, nil
}

func (s *Service) GetRunResult(ctx context.Context, runID string) (RunResultPayload, error) {
	if strings.TrimSpace(runID) == "" {
		return RunResultPayload{}, invalidFmt("运行编号 id 不能为空", "缺少目标运行编号无法查询运行结果", "非空运行编号")
	}
	if s.repo == nil {
		return RunResultPayload{}, ErrNotFound
	}
	rec, err := s.repo.GetRunByID(ctx, runID)
	if err != nil {
		return RunResultPayload{}, err
	}
	if rec.Status == StateRunning {
		return RunResultPayload{}, fmt.Errorf("%w: 运行 %s 尚在执行中：色谱图与全量结果仅在运行完成后生成；正确范围：轮询至 status=READY 后再查询 /result", ErrRunningNotComplete, rec.ID)
	}
	if rec.Status != StateReady {
		return RunResultPayload{}, fmt.Errorf("%w: 运行 %s 状态为 %s，未正常完成：已中止运行不保存色谱图结果；正确范围：仅 status=READY 的运行具备全量结果", ErrRunNotComplete, rec.ID, rec.Status)
	}
	return s.repo.GetRunResult(ctx, rec.ID)
}

func (s *Service) ListRuns(ctx context.Context, limit, offset int) ([]RunRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	if s.repo == nil {
		return []RunRecord{}, nil
	}
	return s.repo.ListRuns(ctx, limit, offset)
}

func (s *Service) AbortRun(ctx context.Context, runID string) (RunRecord, error) {
	if strings.TrimSpace(runID) == "" {
		return RunRecord{}, invalidFmt("运行编号 id 不能为空", "缺少目标运行编号无法执行中止操作", "非空运行编号")
	}
	if s.repo == nil {
		return RunRecord{}, ErrNotFound
	}

	s.mu.RLock()
	act := s.activeRun
	s.mu.RUnlock()
	if act != nil && act.runID == strings.TrimSpace(runID) {
		act.signalAbort()
		<-act.doneCh
		return s.repo.GetRunByID(ctx, runID)
	}

	// Return valves to safe position in memory as well.
	s.mu.Lock()
	s.cfg.InjectionValve = ValveLoad
	s.cfg.SwitchingValve = SwitchNormal
	s.mu.Unlock()

	ev := RunEvent{
		SimTimeS:   0,
		RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Event:      StateAborted,
		Detail:     "运行已中止：加热关闭，进样阀回 LOAD，切换阀回 NORMAL",
	}
	return s.repo.AbortRun(ctx, runID, ev)
}

func generateRunID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("irun-%d", time.Now().UTC().UnixNano())
	}
	return "irun-" + hex.EncodeToString(b[:])
}
