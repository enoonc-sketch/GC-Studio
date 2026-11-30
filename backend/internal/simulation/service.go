package simulation

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/database"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/experiment"
)

// Engine abstracts the native C++ engine client for M0->M1->M2 execution and unit testing.
type Engine interface {
	Version() (string, error)
	ComputeM0Column(in engineclient.M0ColumnInput) (engineclient.M0ColumnResult, error)
	ComputeM0Resolution(in engineclient.M0ResolutionInput) (float64, error)
	GenerateM1Chromatogram(cfg engineclient.M1Config, peaks []engineclient.M1PeakInput) (engineclient.M1ChromatogramResult, error)
	IntegrateTrapezoid(timeS, signal []float64) (float64, error)
	ApplyM2TCD(cfg engineclient.M2TcdConfig, timeS, moleFractionMolMol, outResponseMolMol []float64) (engineclient.M2DetectorStats, error)
	ApplyM2FID(cfg engineclient.M2FidConfig, timeS, massFractionKgKg, outResponseKgS []float64) (engineclient.M2DetectorStats, error)
}

// RunRepository abstracts persistence for simulation_runs.
type RunRepository interface {
	Create(ctx context.Context, run database.SimulationRun) error
	UpdateStatus(ctx context.Context, run database.SimulationRun) error
	GetByID(ctx context.Context, id string) (database.SimulationRun, error)
	ListByExperimentID(ctx context.Context, experimentID string) ([]database.SimulationRun, error)
}

// ExperimentLoader abstracts read access to saved experiments for run/rerun workflows.
type ExperimentLoader interface {
	GetByID(ctx context.Context, id string) (experiment.Experiment, error)
}

// Service orchestrates M0->M1->M2 chromatography simulations.
type Service struct {
	engine  Engine
	runs    RunRepository
	expRepo ExperimentLoader
}

// NewService creates a simulation Service.
func NewService(engine Engine, runs RunRepository, expRepo ExperimentLoader) *Service {
	return &Service{
		engine:  engine,
		runs:    runs,
		expRepo: expRepo,
	}
}

// Preview runs the full M0->M1->M2 pipeline without persisting a simulation_runs record.
func (s *Service) Preview(_ context.Context, in SimulationInput) (SimulationResult, error) {
	if err := in.Validate(); err != nil {
		return SimulationResult{}, err
	}
	return s.executePipeline(in)
}

// Run executes a persisted simulation tied to an existing experiment.
// Status transitions: pending -> running -> done | failed.
// On failure, the failed run record is preserved in storage before returning the error.
func (s *Service) Run(ctx context.Context, req RunRequest) (database.SimulationRun, SimulationResult, error) {
	expID := strings.TrimSpace(req.ExperimentID)
	if expID == "" {
		return database.SimulationRun{}, SimulationResult{}, fmt.Errorf("%w: experiment_id is required", ErrInvalidInput)
	}
	if s.expRepo == nil || s.runs == nil {
		return database.SimulationRun{}, SimulationResult{}, errors.New("simulation persistence is not configured")
	}

	exp, err := s.expRepo.GetByID(ctx, expID)
	if err != nil {
		return database.SimulationRun{}, SimulationResult{}, err
	}

	var in SimulationInput
	if req.Input != nil {
		in = *req.Input
	} else {
		if err := json.Unmarshal(exp.ParamsSnapshot, &in); err != nil {
			return database.SimulationRun{}, SimulationResult{}, fmt.Errorf("%w: experiment params_snapshot is not a valid SimulationInput: %v", ErrInvalidInput, err)
		}
	}

	if err := in.Validate(); err != nil {
		return database.SimulationRun{}, SimulationResult{}, err
	}

	inputSnapshot, err := json.Marshal(in)
	if err != nil {
		return database.SimulationRun{}, SimulationResult{}, fmt.Errorf("marshal input snapshot: %w", err)
	}

	engVer, verErr := s.engine.Version()
	if verErr != nil {
		engVer = "unavailable"
	}

	run := database.SimulationRun{
		ID:            generateRunID(),
		ExperimentID:  exp.ID,
		Status:        StatusPending,
		ModelID:       ModelIDPipeline,
		ModelVersion:  ModelVersionPipeline,
		EngineVersion: engVer,
		Seed:          int64(in.Sampling.RandomSeed),
		InputSnapshot: string(inputSnapshot),
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
	}

	if err := s.runs.Create(ctx, run); err != nil {
		return database.SimulationRun{}, SimulationResult{}, err
	}

	run.Status = StatusRunning
	if err := s.runs.UpdateStatus(ctx, run); err != nil {
		return run, SimulationResult{}, err
	}

	result, execErr := s.executePipeline(in)
	completedAt := time.Now().UTC().Format(time.RFC3339)
	run.CompletedAt = completedAt

	if execErr != nil {
		run.Status = StatusFailed
		run.ErrorCode = extractErrorCode(execErr)
		run.ErrorMessage = execErr.Error()
		_ = s.runs.UpdateStatus(ctx, run)
		return run, SimulationResult{}, execErr
	}

	summaryBytes, err := json.Marshal(map[string]any{
		"detector_type":   result.DetectorType,
		"response_unit":   result.ResponseUnit,
		"num_points":      len(result.TimeS),
		"total_area":      result.TotalArea,
		"saturated":       result.Saturated,
		"saturated_count": result.SaturatedCount,
		"components":      result.Components,
		"resolutions":     result.Resolutions,
	})
	if err != nil {
		run.Status = StatusFailed
		run.ErrorCode = "INTERNAL_ERROR"
		run.ErrorMessage = err.Error()
		_ = s.runs.UpdateStatus(ctx, run)
		return run, SimulationResult{}, err
	}

	run.Status = StatusDone
	run.EngineVersion = result.EngineVersion
	run.ResultSummary = string(summaryBytes)
	run.ResultChecksum = result.ResultChecksum
	if err := s.runs.UpdateStatus(ctx, run); err != nil {
		return run, SimulationResult{}, err
	}

	return run, result, nil
}

// GetRun fetches a persisted simulation run by ID.
func (s *Service) GetRun(ctx context.Context, id string) (database.SimulationRun, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return database.SimulationRun{}, fmt.Errorf("%w: run id is required", ErrInvalidInput)
	}
	run, err := s.runs.GetByID(ctx, id)
	if errors.Is(err, database.ErrSimulationRunNotFound) {
		return database.SimulationRun{}, ErrNotFound
	}
	return run, err
}

func (s *Service) executePipeline(in SimulationInput) (SimulationResult, error) {
	if s.engine == nil {
		return SimulationResult{}, errors.New("simulation engine is not configured")
	}
	engVer, err := s.engine.Version()
	if err != nil {
		return SimulationResult{}, err
	}

	numComp := len(in.Components)
	m0Results := make([]engineclient.M0ColumnResult, numComp)
	m1Metrics := make([]engineclient.M1PeakMetrics, numComp)
	moleCurves := make([][]float64, numComp)
	var timeS []float64

	// Step 1 & 2: M0 (tR, sigma) -> M1 (per-component mole fraction Gaussian curve).
	// Baseline and noise are applied once at the combined chromatogram level.
	m1Cfg := engineclient.M1Config{
		StartTimeS:        in.Sampling.StartTimeS,
		EndTimeS:          in.Sampling.EndTimeS,
		SampleIntervalS:   in.Sampling.SampleIntervalS,
		BaselineSignal:    0.0,
		NoiseStddevSignal: 0.0,
		RandomSeed:        in.Sampling.RandomSeed,
	}

	for i, comp := range in.Components {
		m0In := engineclient.M0ColumnInput{
			ColumnLengthM:    in.Column.ColumnLengthM,
			LinearVelocityMS: in.Column.LinearVelocityMS,
			VanDeemterAM:     in.Column.VanDeemterAM,
			VanDeemterBM2S:   in.Column.VanDeemterBM2S,
			VanDeemterCS:     in.Column.VanDeemterCS,
			CapacityFactor:   comp.CapacityFactor,
			PeakAreaSignalS:  comp.PeakAreaMoleFractionS,
			SampleIntervalS:  in.Sampling.SampleIntervalS,
			FlowMode:         in.Column.FlowMode,
		}
		m0Res, err := s.engine.ComputeM0Column(m0In)
		if err != nil {
			return SimulationResult{}, err
		}
		m0Results[i] = m0Res

		peakIn := []engineclient.M1PeakInput{
			{
				RetentionTimeS:  m0Res.RetentionTimeS,
				SigmaS:          m0Res.SigmaS,
				PeakAreaSignalS: comp.PeakAreaMoleFractionS,
				SpecMode:        engineclient.PeakSpecArea,
			},
		}
		chrom, err := s.engine.GenerateM1Chromatogram(m1Cfg, peakIn)
		if err != nil {
			return SimulationResult{}, err
		}
		if i == 0 {
			timeS = chrom.TimeS
		}
		moleCurves[i] = chrom.Signal
		if len(chrom.Metrics) > 0 {
			m1Metrics[i] = chrom.Metrics[0]
		}
	}

	// Compute adjacent peak resolutions via M0.
	resolutions := make([]ResolutionPair, 0)
	for i := 0; i+1 < numComp; i++ {
		rs, err := s.engine.ComputeM0Resolution(engineclient.M0ResolutionInput{
			RetentionTime1S: m0Results[i].RetentionTimeS,
			PeakWidthBase1S: m0Results[i].PeakWidthBaseS,
			RetentionTime2S: m0Results[i+1].RetentionTimeS,
			PeakWidthBase2S: m0Results[i+1].PeakWidthBaseS,
		})
		if err != nil {
			return SimulationResult{}, err
		}
		resolutions = append(resolutions, ResolutionPair{
			Component1: in.Components[i].Name,
			Component2: in.Components[i+1].Name,
			Resolution: rs,
		})
	}

	// Step 3: M2 detector response (TCD uses mole fractions directly; FID converts to mass fractions first).
	detType := strings.ToUpper(strings.TrimSpace(in.Detector.Type))
	nPts := len(timeS)
	totalResp := make([]float64, nPts)
	compResults := make([]ComponentResult, numComp)
	var responseUnit string
	var satLimit float64

	if detType == DetectorTCD {
		responseUnit = "mol/mol"
		satLimit = in.Detector.SaturationLimitMolMol
		for i, comp := range in.Components {
			compResp := make([]float64, nPts)
			cfg := engineclient.M2TcdConfig{
				CarrierThermalCondWMK:   in.Carrier.ThermalCondWMK,
				ComponentThermalCondWMK: comp.ThermalCondWMK,
				TcdSensitivityPerWMK:    in.Detector.TcdSensitivityPerWMK,
				TimeConstantTauS:        in.Detector.TimeConstantTauS,
				BaselineOffsetMolMol:    0.0,
				BaselineDriftMolMolPerS: 0.0,
				SaturationLimitMolMol:   math.MaxFloat64 / 4.0,
			}
			stats, err := s.engine.ApplyM2TCD(cfg, timeS, moleCurves[i], compResp)
			if err != nil {
				return SimulationResult{}, err
			}
			area, err := s.engine.IntegrateTrapezoid(timeS, compResp)
			if err != nil {
				return SimulationResult{}, err
			}
			for j := 0; j < nPts; j++ {
				totalResp[j] += compResp[j]
			}
			compResults[i] = ComponentResult{
				Name:           comp.Name,
				M0:             m0Results[i],
				M1:             m1Metrics[i],
				DetectorGain:   stats.EffectiveGain,
				IntegratedArea: area,
			}
		}
		// Apply shared baseline offset & linear drift once on combined TCD output.
		t0 := timeS[0]
		for j := 0; j < nPts; j++ {
			totalResp[j] += in.Detector.BaselineOffsetMolMol + in.Detector.BaselineDriftMolMolPerS*(timeS[j]-t0)
		}
	} else {
		responseUnit = "kg/s"
		satLimit = in.Detector.SaturationLimitKgS
		molarMasses := make([]float64, numComp)
		for i, comp := range in.Components {
			molarMasses[i] = comp.MolarMassKgMol
		}
		massCurves, err := ConvertMoleFractionsToMassFractions(in.Carrier.MolarMassKgMol, molarMasses, moleCurves)
		if err != nil {
			return SimulationResult{}, err
		}

		for i, comp := range in.Components {
			compResp := make([]float64, nPts)
			cfg := engineclient.M2FidConfig{
				CarrierMassFlowKgS:    in.Carrier.CarrierMassFlowKgS,
				EffectiveCarbonNumber: comp.EffectiveCarbonNumber,
				FidCarbonFactorPerECN: in.Detector.FidCarbonFactorPerECN,
				TimeConstantTauS:      in.Detector.TimeConstantTauS,
				BaselineOffsetKgS:     0.0,
				BaselineDriftKgSPerS:  0.0,
				SaturationLimitKgS:    math.MaxFloat64 / 4.0,
			}
			stats, err := s.engine.ApplyM2FID(cfg, timeS, massCurves[i], compResp)
			if err != nil {
				return SimulationResult{}, err
			}
			area, err := s.engine.IntegrateTrapezoid(timeS, compResp)
			if err != nil {
				return SimulationResult{}, err
			}
			for j := 0; j < nPts; j++ {
				totalResp[j] += compResp[j]
			}
			compResults[i] = ComponentResult{
				Name:           comp.Name,
				M0:             m0Results[i],
				M1:             m1Metrics[i],
				DetectorGain:   stats.EffectiveGain,
				IntegratedArea: area,
			}
		}
		// Apply shared baseline offset & linear drift once on combined FID output.
		t0 := timeS[0]
		for j := 0; j < nPts; j++ {
			totalResp[j] += in.Detector.BaselineOffsetKgS + in.Detector.BaselineDriftKgSPerS*(timeS[j]-t0)
		}
	}

	// Apply final detector saturation clamp & count on combined response.
	var satCount uint64
	for j := 0; j < nPts; j++ {
		if totalResp[j] > satLimit {
			totalResp[j] = satLimit
			satCount++
		} else if totalResp[j] < -satLimit {
			totalResp[j] = -satLimit
			satCount++
		}
	}

	totalArea, err := s.engine.IntegrateTrapezoid(timeS, totalResp)
	if err != nil {
		return SimulationResult{}, err
	}

	return SimulationResult{
		ModelID:        ModelIDPipeline,
		ModelVersion:   ModelVersionPipeline,
		EngineVersion:  engVer,
		DetectorType:   detType,
		ResponseUnit:   responseUnit,
		TimeS:          timeS,
		Response:       totalResp,
		Components:     compResults,
		Resolutions:    resolutions,
		TotalArea:      totalArea,
		Saturated:      satCount > 0,
		SaturatedCount: satCount,
		ResultChecksum: computeResultChecksum(timeS, totalResp),
	}, nil
}

func computeResultChecksum(timeS, resp []float64) string {
	h := sha256.New()
	var buf [8]byte
	for i := range timeS {
		binary.LittleEndian.PutUint64(buf[:], math.Float64bits(timeS[i]))
		h.Write(buf[:])
		binary.LittleEndian.PutUint64(buf[:], math.Float64bits(resp[i]))
		h.Write(buf[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func extractErrorCode(err error) string {
	var engErr *engineclient.EngineError
	if errors.As(err, &engErr) {
		return engErr.Code
	}
	if errors.Is(err, ErrInvalidInput) {
		return "INVALID_INPUT"
	}
	return "SIMULATION_FAILED"
}

func generateRunID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("run-%d", time.Now().UTC().UnixNano())
	}
	return "run-" + hex.EncodeToString(b[:])
}
