package columnlib

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
)

var ErrInvalidFilter = errors.New("柱库筛选参数无效")

// ColumnRecord represents a joined view of gc_columns, gc_stationary_phases, and gc_column_specs.
// Nullable spec fields use pointers so missing manufacturer values remain NULL rather than 0.
type ColumnRecord struct {
	ID                    string   `json:"id"`
	Manufacturer          string   `json:"manufacturer"`
	ModelName             string   `json:"model_name"`
	ColumnType            string   `json:"column_type"`
	StationaryPhaseID     string   `json:"stationary_phase_id"`
	StationaryPhaseName   string   `json:"stationary_phase_name"`
	StationaryPhaseChem   string   `json:"stationary_phase_chemistry"`
	Polarity              string   `json:"polarity"`
	SourceRef             string   `json:"source_ref"`
	Notes                 string   `json:"notes,omitempty"`
	LengthM               *float64 `json:"length_m"`
	InnerDiameterM        *float64 `json:"inner_diameter_m"`
	FilmThicknessM        *float64 `json:"film_thickness_m"`
	MinTempK              *float64 `json:"min_temp_k"`
	MaxTempIsothermalK    *float64 `json:"max_temp_isothermal_k"`
	MaxTempProgramK       *float64 `json:"max_temp_program_k"`
	SupportedCarrierGases []string `json:"supported_carrier_gases"`
	SupportedDetectors    []string `json:"supported_detectors"`
	SpecSourceRef         string   `json:"spec_source_ref"`
}

// FilterRequest specifies hard constraints only (temperature, carrier gas, detector).
// No scoring, ranking, or Pareto optimization is performed in V1.0.
type FilterRequest struct {
	OperatingTempK *float64 `json:"operating_temp_k,omitempty"`
	CarrierGas     string   `json:"carrier_gas,omitempty"`
	DetectorType   string   `json:"detector_type,omitempty"`
}

// RejectionReason explains a single violated hard constraint.
type RejectionReason struct {
	Constraint string `json:"constraint"`
	Code       string `json:"code"`
	Message    string `json:"message"`
}

// RejectedColumn pairs a blocked candidate column with all violated hard constraints.
type RejectedColumn struct {
	Column  ColumnRecord      `json:"column"`
	Reasons []RejectionReason `json:"reasons"`
}

// FilterResult separates eligible candidates from rejected candidates without ranking.
type FilterResult struct {
	TotalCount    int              `json:"total_count"`
	EligibleCount int              `json:"eligible_count"`
	RejectedCount int              `json:"rejected_count"`
	Eligible      []ColumnRecord   `json:"eligible"`
	Rejected      []RejectedColumn `json:"rejected"`
}

// Repository isolates SQLite persistence from column library filtering logic.
type Repository interface {
	ListAll(ctx context.Context) ([]ColumnRecord, error)
}

// Validate checks finiteness and physical domain constraints for FilterRequest.
func (r FilterRequest) Validate() error {
	if r.OperatingTempK != nil {
		v := *r.OperatingTempK
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return fmt.Errorf("%w: 运行柱温 operating_temp_k 必须为有限正数：开尔文零度是绝对零度，零或负温度在物理上不存在，无法与色谱柱耐温范围比对；正确范围：> 0 K 的有限正数", ErrInvalidFilter)
		}
	}
	if r.DetectorType != "" {
		det := strings.ToUpper(strings.TrimSpace(r.DetectorType))
		if det != "TCD" && det != "FID" {
			return fmt.Errorf("%w: 检测器类型 detector_type 无效：V1.0 仅支持浓度型 TCD 与质量型 FID 的硬约束筛选；正确范围：仅支持 TCD 或 FID", ErrInvalidFilter)
		}
	}
	return nil
}
