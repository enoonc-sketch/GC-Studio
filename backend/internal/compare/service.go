package compare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/columnlib"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/experiment"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
)

// P4Engine abstracts the P4.1 native engine calls required by candidate comparison.
type P4Engine interface {
	ComputeP4PressureDrop(in engineclient.P4PressureDropInput) (engineclient.P4PressureDropResult, error)
	ComputeP4JamesMartin(in engineclient.P4JamesMartinInput) (engineclient.P4JamesMartinResult, error)
	ComputeP4RetentionCorrected(in engineclient.P4RetentionInput) (engineclient.P4RetentionResult, error)
}

// PreviewRunner abstracts the B1.4 M0->M1->M2 non-persisting simulation preview.
type PreviewRunner interface {
	Preview(ctx context.Context, in simulation.SimulationInput) (simulation.SimulationResult, error)
}

// ColumnCatalog abstracts B2.2 column listing and hard-constraint applicability checks.
type ColumnCatalog interface {
	ListColumns(ctx context.Context) ([]columnlib.ColumnRecord, error)
	FilterColumns(ctx context.Context, req columnlib.FilterRequest) (columnlib.FilterResult, error)
}

// ExperimentLoader abstracts read-only access to saved experiment snapshots.
type ExperimentLoader interface {
	GetByID(ctx context.Context, id string) (experiment.Experiment, error)
}

// Service performs pure-computation candidate column comparison without persistence or ranking.
type Service struct {
	p4      P4Engine
	sim     PreviewRunner
	columns ColumnCatalog
	expRepo ExperimentLoader
}

// NewService constructs a candidate column comparison Service.
func NewService(p4 P4Engine, sim PreviewRunner, columns ColumnCatalog, expRepo ExperimentLoader) *Service {
	return &Service{
		p4:      p4,
		sim:     sim,
		columns: columns,
		expRepo: expRepo,
	}
}

// Compare evaluates each candidate column in req.ColumnIDs through P4.1 pressure correction
// and the full M0->M1->M2 pipeline, preserving input order without scoring or ranking.
func (s *Service) Compare(ctx context.Context, req CompareRequest) (CompareResult, error) {
	if err := req.Validate(); err != nil {
		return CompareResult{}, err
	}
	if s.p4 == nil || s.sim == nil || s.columns == nil {
		return CompareResult{}, errors.New("comparison service dependencies are not configured")
	}

	baseInput, err := s.resolveInput(ctx, req)
	if err != nil {
		return CompareResult{}, err
	}
	if err := baseInput.Validate(); err != nil {
		return CompareResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	allCols, err := s.columns.ListColumns(ctx)
	if err != nil {
		return CompareResult{}, err
	}
	colByID := make(map[string]columnlib.ColumnRecord, len(allCols))
	for _, c := range allCols {
		colByID[c.ID] = c
	}

	selected := make([]columnlib.ColumnRecord, len(req.ColumnIDs))
	for i, rawID := range req.ColumnIDs {
		id := strings.TrimSpace(rawID)
		col, ok := colByID[id]
		if !ok {
			return CompareResult{}, fmt.Errorf("%w: 未知候选柱编号 %q：柱库中不存在该色谱柱，无法读取柱长、内径和耐温上限等物理规格；正确范围：请先通过 GET /api/v1/columns 获取有效柱 ID", ErrInvalidInput, id)
		}
		selected[i] = col
	}

	opTemp := baseInput.Carrier.ColumnTemperatureK
	filterRes, err := s.columns.FilterColumns(ctx, columnlib.FilterRequest{
		OperatingTempK: &opTemp,
		CarrierGas:     baseInput.Carrier.Name,
		DetectorType:   baseInput.Detector.Type,
	})
	if err != nil {
		return CompareResult{}, err
	}
	reasonsByID := make(map[string][]columnlib.RejectionReason, len(filterRes.Rejected))
	for _, rej := range filterRes.Rejected {
		reasonsByID[rej.Column.ID] = rej.Reasons
	}

	items := make([]ColumnComparisonItem, 0, len(selected))
	for _, col := range selected {
		item, err := s.evaluateColumn(ctx, col, baseInput, req.Pressure, reasonsByID[col.ID])
		if err != nil {
			return CompareResult{}, err
		}
		items = append(items, item)
	}

	return CompareResult{
		Count: len(items),
		Items: items,
	}, nil
}

func (s *Service) resolveInput(ctx context.Context, req CompareRequest) (simulation.SimulationInput, error) {
	if req.Input != nil {
		return *req.Input, nil
	}
	if s.expRepo == nil {
		return simulation.SimulationInput{}, fmt.Errorf("%w: 实验仓储未配置：无法按 experiment_id 读取已保存的参数快照；正确范围：请在请求体中直接传入 input", ErrInvalidInput)
	}
	exp, err := s.expRepo.GetByID(ctx, strings.TrimSpace(req.ExperimentID))
	if err != nil {
		if errors.Is(err, experiment.ErrNotFound) {
			return simulation.SimulationInput{}, fmt.Errorf("%w: 实验 %q 不存在：无法读取对应的实验参数快照；正确范围：请传入已保存的 experiment_id 或直接提供 input", ErrInvalidInput, req.ExperimentID)
		}
		return simulation.SimulationInput{}, err
	}
	var in simulation.SimulationInput
	if err := json.Unmarshal(exp.ParamsSnapshot, &in); err != nil {
		return simulation.SimulationInput{}, fmt.Errorf("%w: 实验参数快照 params_snapshot 解析失败：无法还原为有效仿真参数（%v）；正确范围：符合 SimulationInput 契约的 JSON 对象", ErrInvalidInput, err)
	}
	return in, nil
}

func (s *Service) evaluateColumn(
	ctx context.Context,
	col columnlib.ColumnRecord,
	baseInput simulation.SimulationInput,
	pressure PressureParams,
	reasons []columnlib.RejectionReason,
) (ColumnComparisonItem, error) {
	colLenM := baseInput.Column.ColumnLengthM
	if col.LengthM != nil && *col.LengthM > 0 {
		colLenM = *col.LengthM
	}

	var innerDiaM float64
	if col.InnerDiameterM != nil && *col.InnerDiameterM > 0 {
		innerDiaM = *col.InnerDiameterM
	} else if pressure.DefaultInnerDiameterM != nil {
		innerDiaM = *pressure.DefaultInnerDiameterM
	} else {
		return ColumnComparisonItem{}, fmt.Errorf("%w: 候选柱 %q 缺少内径规格且未提供 default_inner_diameter_m：压降公式 Δp=32ηLū/dc² 必须依赖毛细管内径 dc 才能计算；正确范围：补充 > 0 m 的 default_inner_diameter_m", ErrInvalidInput, col.ID)
	}

	pdRes, err := s.p4.ComputeP4PressureDrop(engineclient.P4PressureDropInput{
		ColumnLengthM:    colLenM,
		InnerDiameterM:   innerDiaM,
		ViscosityPaS:     pressure.CarrierViscosityPaS,
		AvgVelocityMS:    baseInput.Column.LinearVelocityMS,
		OutletPressurePa: pressure.OutletPressurePa,
		Mode:             engineclient.P4PressureForward,
	})
	if err != nil {
		return ColumnComparisonItem{}, err
	}

	inletPa := pdRes.InletPressurePa
	if pressure.InletPressurePa != nil {
		inletPa = *pressure.InletPressurePa
	}

	outletVelMS := baseInput.Column.LinearVelocityMS
	if pressure.OutletVelocityMS != nil {
		outletVelMS = *pressure.OutletVelocityMS
	}

	jmRes, err := s.p4.ComputeP4JamesMartin(engineclient.P4JamesMartinInput{
		ColumnLengthM:    colLenM,
		InletPressurePa:  inletPa,
		OutletPressurePa: pressure.OutletPressurePa,
		OutletVelocityMS: outletVelMS,
	})
	if err != nil {
		return ColumnComparisonItem{}, err
	}

	simIn := baseInput
	simIn.Column.ColumnLengthM = colLenM
	simIn.Column.LinearVelocityMS = jmRes.AvgVelocityMS

	simRes, err := s.sim.Preview(ctx, simIn)
	if err != nil {
		return ColumnComparisonItem{}, err
	}

	compMetrics := make([]ComponentMetric, len(baseInput.Components))
	totalAnalysisTimeS := jmRes.CorrectedDeadTimeS
	for i, comp := range baseInput.Components {
		retRes, err := s.p4.ComputeP4RetentionCorrected(engineclient.P4RetentionInput{
			ColumnLengthM:    colLenM,
			InletPressurePa:  inletPa,
			OutletPressurePa: pressure.OutletPressurePa,
			OutletVelocityMS: outletVelMS,
			CapacityFactor:   comp.CapacityFactor,
		})
		if err != nil {
			return ColumnComparisonItem{}, err
		}

		sigmaS := simRes.Components[i].M0.SigmaS
		wbS := simRes.Components[i].M0.PeakWidthBaseS
		endTimeS := retRes.RetentionTimeS + wbS
		if endTimeS > totalAnalysisTimeS {
			totalAnalysisTimeS = endTimeS
		}

		compMetrics[i] = ComponentMetric{
			Name:                    comp.Name,
			CapacityFactor:          comp.CapacityFactor,
			CorrectedRetentionTimeS: retRes.RetentionTimeS,
			AdjustedRetentionTimeS:  retRes.AdjustedRetentionS,
			SigmaS:                  sigmaS,
			PeakWidthBaseS:          wbS,
			IntegratedArea:          simRes.Components[i].IntegratedArea,
		}
	}

	var minRs *float64
	for _, pair := range simRes.Resolutions {
		v := pair.Resolution
		if minRs == nil || v < *minRs {
			copyV := v
			minRs = &copyV
		}
	}

	applicability := ApplicabilityApplicable
	if len(reasons) > 0 {
		applicability = ApplicabilityNotApplicable
	} else {
		reasons = []columnlib.RejectionReason{}
	}

	return ColumnComparisonItem{
		ColumnID:             col.ID,
		Manufacturer:         col.Manufacturer,
		ModelName:            col.ModelName,
		ColumnType:           col.ColumnType,
		ColumnLengthM:        colLenM,
		InnerDiameterM:       innerDiaM,
		Applicability:        applicability,
		ApplicabilityReasons: reasons,
		PressureDropPa:       pdRes.PressureDropPa,
		InletPressurePa:      inletPa,
		OutletPressurePa:     pressure.OutletPressurePa,
		PressureRatio:        jmRes.PressureRatio,
		CompressibilityJ:     jmRes.CompressibilityJ,
		AvgVelocityMS:        jmRes.AvgVelocityMS,
		DeadTimeS:            jmRes.CorrectedDeadTimeS,
		TotalAnalysisTimeS:   totalAnalysisTimeS,
		MinResolution:        minRs,
		Resolutions:          simRes.Resolutions,
		Components:           compMetrics,
		DetectorType:         simRes.DetectorType,
		ResponseUnit:         simRes.ResponseUnit,
		Saturated:            simRes.Saturated,
		SaturatedCount:       simRes.SaturatedCount,
		ResultChecksum:       simRes.ResultChecksum,
		TimeS:                simRes.TimeS,
		Response:             simRes.Response,
	}, nil
}
