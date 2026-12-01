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

// ProgrammedPreviewRunner abstracts simulation.Service.ProgrammedPreview.
type ProgrammedPreviewRunner interface {
	ProgrammedPreview(ctx context.Context, in simulation.ProgrammedPreviewInput, colChecker simulation.ColumnConstraintChecker) (simulation.ProgrammedPreviewResult, error)
	ProgrammedPreviewWithTrajectory(ctx context.Context, in simulation.ProgrammedPreviewInput, traj []simulation.TrajectoryPoint, colChecker simulation.ColumnConstraintChecker) (simulation.ProgrammedPreviewResult, error)
}

// Service manages the virtual GC configuration, readiness checks, and run lifecycle state machine.
type Service struct {
	mu         sync.RWMutex
	cfg        VirtualInstrumentConfig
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
	s.mu.RUnlock()

	if s.repo != nil {
		if stored, err := s.repo.GetInstrument(ctx, cfg.ID); err == nil {
			cfg = stored
		} else if !errors.Is(err, ErrNotFound) {
			return InstrumentStatusSnapshot{}, err
		}
	}
	return cfg.Snapshot(), nil
}

func (s *Service) StartRun(ctx context.Context, req StartRunRequest) (StartRunResponse, error) {
	if s.sim == nil {
		return StartRunResponse{}, errors.New("simulation service is not configured")
	}

	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	if req.Instrument != nil {
		cfg = *req.Instrument
		cfg.ApplyDefaults()
		if err := cfg.Validate(); err != nil {
			return StartRunResponse{}, err
		}
	} else {
		cfg.ApplyDefaults()
		if err := cfg.Validate(); err != nil {
			return StartRunResponse{}, err
		}
	}

	injectTimeS := DefaultInjectTimeS
	if req.InjectTimeS != nil {
		if math.IsNaN(*req.InjectTimeS) || math.IsInf(*req.InjectTimeS, 0) || *req.InjectTimeS <= 0 {
			return StartRunResponse{}, invalidFmt(
				"进样保持时间 inject_time_s 必须为有限正数",
				"零或负进样时间无法完成定量环切入载气流路动作",
				"> 0 s 的有限正数（默认 1.0 s）",
			)
		}
		injectTimeS = *req.InjectTimeS
	}

	standbyTempK := req.Simulation.TemperatureProg.InitialTempK
	if req.StandbyTempK != nil {
		if math.IsNaN(*req.StandbyTempK) || math.IsInf(*req.StandbyTempK, 0) || *req.StandbyTempK <= 0 {
			return StartRunResponse{}, invalidFmt(
				"待机温度 standby_temp_k 必须为有限正数",
				"绝对温度不能为零或负",
				"> 0 K 的有限正数",
			)
		}
		standbyTempK = *req.StandbyTempK
	}

	// Pre-start readiness check (all 5 conditions required).
	if reasons := cfg.CheckReadiness(req.Simulation.Detector.Type); len(reasons) > 0 {
		return StartRunResponse{}, fmt.Errorf("%w: 仪器启动前就绪检查未通过：%s", ErrInvalidInput, strings.Join(reasons, "；"))
	}

	totalDurS, err := req.Simulation.TemperatureProg.ComputeTotalDuration()
	if err != nil {
		if errors.Is(err, simulation.ErrInvalidInput) {
			return StartRunResponse{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		return StartRunResponse{}, err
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

	// Single pass: simulate actual oven PID + inlet pressure (PRESSURE or FLOW) + enabled detector thermal trajectories.
	stepPts, metrics, finalTempK, finalPressPa := SimulateProgramTrackingWithTrajectory(
		cfg.Oven,
		cfg.Pressure,
		cfg.TCD,
		cfg.FID,
		flowCtx,
		req.Simulation.TemperatureProg,
		totalDurS,
		standbyTempK,
	)

	detType := strings.ToUpper(strings.TrimSpace(req.Simulation.Detector.Type))
	simIn := req.Simulation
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
		{
			Seq:        1,
			SimTimeS:   0.0,
			RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
			Event:      StateReady,
			Detail:     "启动前就绪检查通过（炉温、压力、检测器、进样阀 LOAD、切换阀 NORMAL）",
		},
		{
			Seq:        2,
			SimTimeS:   0.0,
			RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
			Event:      StateInject,
			Detail:     fmt.Sprintf("进样阀切换至 INJECT，保持 %.3f s 后回位 LOAD", injectTimeS),
		},
		{
			Seq:        3,
			SimTimeS:   injectTimeS,
			RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
			Event:      StateRunning,
			Detail:     fmt.Sprintf("按 PID 实际炉温与压力轨迹运行分离（耦合模式，总程序时长 %.3f s，快算模式）", simRes.TotalProgramDurationS),
		},
		{
			Seq:        4,
			SimTimeS:   injectTimeS + simRes.TotalProgramDurationS,
			RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
			Event:      StateCooling,
			Detail:     fmt.Sprintf("加热关闭，降温至待机温度 %.2f K（耗时 %.3f s）", standbyTempK, metrics.CoolingDurationS),
		},
		{
			Seq:        5,
			SimTimeS:   injectTimeS + simRes.TotalProgramDurationS + metrics.CoolingDurationS,
			RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
			Event:      StateReady,
			Detail:     fmt.Sprintf("降温完成（当前炉温 %.2f K，实际压力 %.1f Pa），回到就绪态", finalTempK, finalPressPa),
		},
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
	s.repo.UpsertInstrument(ctx, cfg, time.Now().UTC().Format(time.RFC3339Nano))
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

func (s *Service) GetRun(ctx context.Context, runID string) (RunRecord, error) {
	if strings.TrimSpace(runID) == "" {
		return RunRecord{}, invalidFmt("运行编号 id 不能为空", "缺少目标运行编号无法查询运行记录", "非空运行编号")
	}
	if s.repo == nil {
		return RunRecord{}, ErrNotFound
	}
	return s.repo.GetRunByID(ctx, runID)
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
