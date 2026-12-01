package compare

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/columnlib"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
)

const (
	MaxCandidateColumns = 30

	ApplicabilityApplicable    = "applicable"
	ApplicabilityNotApplicable = "not_applicable"
)

var ErrInvalidInput = errors.New("候选柱比较参数无效")

// PressureParams supplies SI physical parameters required for P4.1 pressure drop
// and James-Martin compressibility correction.
type PressureParams struct {
	CarrierViscosityPaS   float64  `json:"carrier_viscosity_pa_s"`
	OutletPressurePa      float64  `json:"outlet_pressure_pa"`
	InletPressurePa       *float64 `json:"inlet_pressure_pa,omitempty"`
	OutletVelocityMS      *float64 `json:"outlet_velocity_m_s,omitempty"`
	DefaultInnerDiameterM *float64 `json:"default_inner_diameter_m,omitempty"`
}

// CompareRequest is the payload for POST /api/v1/columns/compare.
// Either Input or ExperimentID (to reuse a saved experiment's params_snapshot) must be provided.
type CompareRequest struct {
	ColumnIDs    []string                    `json:"column_ids"`
	ExperimentID string                      `json:"experiment_id,omitempty"`
	Input        *simulation.SimulationInput `json:"input,omitempty"`
	Pressure     PressureParams              `json:"pressure"`
}

// ComponentMetric holds per-component pressure-corrected retention and peak metrics (SI units).
type ComponentMetric struct {
	Name                    string  `json:"name"`
	CapacityFactor          float64 `json:"capacity_factor"`
	CorrectedRetentionTimeS float64 `json:"corrected_retention_time_s"`
	AdjustedRetentionTimeS  float64 `json:"adjusted_retention_time_s"`
	SigmaS                  float64 `json:"sigma_s"`
	PeakWidthBaseS          float64 `json:"peak_width_base_s"`
	IntegratedArea          float64 `json:"integrated_area"`
}

// ColumnComparisonItem holds all computed metrics, time series, and applicability status
// for one candidate column. No score, rank, or recommendation is included.
type ColumnComparisonItem struct {
	ColumnID             string                      `json:"column_id"`
	Manufacturer         string                      `json:"manufacturer"`
	ModelName            string                      `json:"model_name"`
	ColumnType           string                      `json:"column_type"`
	ColumnLengthM        float64                     `json:"column_length_m"`
	InnerDiameterM       float64                     `json:"inner_diameter_m"`
	Applicability        string                      `json:"applicability"`
	ApplicabilityReasons []columnlib.RejectionReason `json:"applicability_reasons"`
	PressureDropPa       float64                     `json:"pressure_drop_pa"`
	InletPressurePa      float64                     `json:"inlet_pressure_pa"`
	OutletPressurePa     float64                     `json:"outlet_pressure_pa"`
	PressureRatio        float64                     `json:"pressure_ratio"`
	CompressibilityJ     float64                     `json:"compressibility_j"`
	AvgVelocityMS        float64                     `json:"avg_velocity_m_s"`
	DeadTimeS            float64                     `json:"dead_time_s"`
	TotalAnalysisTimeS   float64                     `json:"total_analysis_time_s"`
	MinResolution        *float64                    `json:"min_resolution"`
	Resolutions          []simulation.ResolutionPair `json:"resolutions"`
	Components           []ComponentMetric           `json:"components"`
	DetectorType         string                      `json:"detector_type"`
	ResponseUnit         string                      `json:"response_unit"`
	Saturated            bool                        `json:"saturated"`
	SaturatedCount       uint64                      `json:"saturated_count"`
	ResultChecksum       string                      `json:"result_checksum"`
	TimeS                []float64                   `json:"time_s"`
	Response             []float64                   `json:"response"`
}

// CompareResult returns candidate column metrics strictly in the input column_ids order.
type CompareResult struct {
	Count int                    `json:"count"`
	Items []ColumnComparisonItem `json:"items"`
}

// Validate checks request-level bounds with Chinese physical explanations and valid ranges.
func (r CompareRequest) Validate() error {
	if len(r.ColumnIDs) == 0 {
		return fmt.Errorf("%w: 候选柱列表 column_ids 不能为空：至少需要指定 1 根候选柱才能执行仿真比较；正确范围：1 到 %d 个柱 ID", ErrInvalidInput, MaxCandidateColumns)
	}
	if len(r.ColumnIDs) > MaxCandidateColumns {
		return fmt.Errorf("%w: 候选柱列表 column_ids 数量超限：单次比较过多候选柱会导致计算耗时和响应体过大；正确范围：1 到 %d 个柱 ID", ErrInvalidInput, MaxCandidateColumns)
	}
	for i, id := range r.ColumnIDs {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("%w: column_ids[%d] 不能为空：无法用空编号在柱库中检索候选柱规格；正确范围：非空柱 ID", ErrInvalidInput, i)
		}
	}
	if r.Input == nil && strings.TrimSpace(r.ExperimentID) == "" {
		return fmt.Errorf("%w: 必须提供 input 或 experiment_id：比较服务需要实验参数（或已保存实验快照）来驱动仿真计算；正确范围：传入完整 input 或有效的 experiment_id", ErrInvalidInput)
	}

	if err := checkFinitePos(
		"载气黏度 pressure.carrier_viscosity_pa_s",
		r.Pressure.CarrierViscosityPaS,
		"气体黏度恒为正，零或负值会导致 Hagen-Poiseuille 压降公式 Δp=32ηLū/dc² 算出零压降或负压降",
		"> 0 Pa·s 的有限正数",
	); err != nil {
		return err
	}
	if err := checkFinitePos(
		"柱出口绝对压力 pressure.outlet_pressure_pa",
		r.Pressure.OutletPressurePa,
		"绝对压力不能为零或负，否则压力比 P=Pi/Po 会出现除零或负压比",
		"> 0 Pa 的有限正数",
	); err != nil {
		return err
	}
	if r.Pressure.InletPressurePa != nil {
		pi := *r.Pressure.InletPressurePa
		if math.IsNaN(pi) || math.IsInf(pi, 0) {
			return fmt.Errorf("%w: 柱入口绝对压力 pressure.inlet_pressure_pa 必须为有限数值：非有限压力无法计算压力比 P=Pi/Po 与压缩因子 j；正确范围：>= outlet_pressure_pa 的有限正数（单位：Pa）", ErrInvalidInput)
		}
		if pi < r.Pressure.OutletPressurePa {
			return fmt.Errorf("%w: 柱入口绝对压力 pressure.inlet_pressure_pa 不能小于出口压力 outlet_pressure_pa：载气需在入口不低于出口压力下正向流动，否则会产生倒流且 James-Martin 修正不适用；正确范围：Pi >= Po（单位：Pa）", ErrInvalidInput)
		}
	}
	if r.Pressure.OutletVelocityMS != nil {
		if err := checkFinitePos(
			"柱出口线速度 pressure.outlet_velocity_m_s",
			*r.Pressure.OutletVelocityMS,
			"出口线速度必须为正，零或负值会导致平均线速度 ū=u0·j 与死时间 tM=L/ū 无法计算",
			"> 0 m/s 的有限正数",
		); err != nil {
			return err
		}
	}
	if r.Pressure.DefaultInnerDiameterM != nil {
		if err := checkFinitePos(
			"默认柱内径 pressure.default_inner_diameter_m",
			*r.Pressure.DefaultInnerDiameterM,
			"毛细管内径是物理尺寸，零或负值会导致压降公式 Δp=32ηLū/dc² 出现除零",
			"> 0 m 的有限正数",
		); err != nil {
			return err
		}
	}
	return nil
}

func checkFinitePos(label string, v float64, reason, validRange string) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return fmt.Errorf("%w: %s 必须为有限正数：%s；正确范围：%s", ErrInvalidInput, label, reason, validRange)
	}
	return nil
}
