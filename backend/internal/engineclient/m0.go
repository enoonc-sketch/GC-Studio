package engineclient

import "math"

const (
	FlowModeConstantFlow     int32 = 1
	FlowModeConstantPressure int32 = 2
)

// M0ColumnInput mirrors C struct GcM0ColumnInput (strict SI units).
type M0ColumnInput struct {
	ColumnLengthM    float64 `json:"column_length_m"`
	LinearVelocityMS float64 `json:"linear_velocity_m_s"`
	VanDeemterAM     float64 `json:"van_deemter_a_m"`
	VanDeemterBM2S   float64 `json:"van_deemter_b_m2_s"`
	VanDeemterCS     float64 `json:"van_deemter_c_s"`
	CapacityFactor   float64 `json:"capacity_factor"`
	PeakAreaSignalS  float64 `json:"peak_area_signal_s"`
	SampleIntervalS  float64 `json:"sample_interval_s"`
	FlowMode         int32   `json:"flow_mode"`
	Reserved         int32   `json:"-"`
}

// M0ColumnResult mirrors C struct GcM0ColumnResult (strict SI units).
type M0ColumnResult struct {
	PlateHeightM      float64 `json:"plate_height_m"`
	PlateNumber       float64 `json:"plate_number"`
	OptimalVelocityMS float64 `json:"optimal_velocity_m_s"`
	MinPlateHeightM   float64 `json:"min_plate_height_m"`
	DeadTimeS         float64 `json:"dead_time_s"`
	RetentionTimeS    float64 `json:"retention_time_s"`
	SigmaS            float64 `json:"sigma_s"`
	PeakWidthBaseS    float64 `json:"peak_width_base_s"`
	PeakWidthHalfS    float64 `json:"peak_width_half_s"`
	PeakHeightSignal  float64 `json:"peak_height_signal"`
}

// M0ResolutionInput mirrors C struct GcM0ResolutionInput (strict SI units).
type M0ResolutionInput struct {
	RetentionTime1S float64 `json:"retention_time_1_s"`
	PeakWidthBase1S float64 `json:"peak_width_base_1_s"`
	RetentionTime2S float64 `json:"retention_time_2_s"`
	PeakWidthBase2S float64 `json:"peak_width_base_2_s"`
}

// Validate checks finiteness and physical domain constraints for M0ColumnInput.
func (in M0ColumnInput) Validate() error {
	vals := []float64{
		in.ColumnLengthM,
		in.LinearVelocityMS,
		in.VanDeemterAM,
		in.VanDeemterBM2S,
		in.VanDeemterCS,
		in.CapacityFactor,
		in.PeakAreaSignalS,
		in.SampleIntervalS,
	}
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "all M0 input parameters must be finite numbers", nil)
		}
	}
	if in.ColumnLengthM <= 0 ||
		in.LinearVelocityMS <= 0 ||
		in.VanDeemterAM < 0 ||
		in.VanDeemterBM2S <= 0 ||
		in.VanDeemterCS <= 0 ||
		in.CapacityFactor < 0 ||
		in.PeakAreaSignalS < 0 ||
		in.SampleIntervalS <= 0 {
		return newError(ErrCodeOutOfRange, "M0 input parameters violate physical domain bounds", nil)
	}
	if in.FlowMode != FlowModeConstantFlow && in.FlowMode != FlowModeConstantPressure {
		return newError(ErrCodeOutOfRange, "flow_mode must be constant_flow (1) or constant_pressure (2)", nil)
	}
	return nil
}

// Validate checks finiteness and positive bounds for M0ResolutionInput.
func (in M0ResolutionInput) Validate() error {
	vals := []float64{
		in.RetentionTime1S,
		in.PeakWidthBase1S,
		in.RetentionTime2S,
		in.PeakWidthBase2S,
	}
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "resolution inputs must be finite numbers", nil)
		}
		if v <= 0 {
			return newError(ErrCodeOutOfRange, "retention times and peak widths must be > 0", nil)
		}
	}
	return nil
}

// ComputeM0Column invokes gc_m0_compute_column in the native C++ engine.
func (c *Client) ComputeM0Column(in M0ColumnInput) (M0ColumnResult, error) {
	if err := in.Validate(); err != nil {
		return M0ColumnResult{}, err
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return M0ColumnResult{}, c.lastErr
		}
		return M0ColumnResult{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}

	res, err := c.loader.ComputeM0Column(in)
	if err != nil {
		return M0ColumnResult{}, asEngineError(err, ErrCodeCallFailed)
	}
	return res, nil
}

// ComputeM0Resolution invokes gc_m0_compute_resolution in the native C++ engine.
func (c *Client) ComputeM0Resolution(in M0ResolutionInput) (float64, error) {
	if err := in.Validate(); err != nil {
		return 0, err
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return 0, c.lastErr
		}
		return 0, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}

	rs, err := c.loader.ComputeM0Resolution(in)
	if err != nil {
		return 0, asEngineError(err, ErrCodeCallFailed)
	}
	if math.IsNaN(rs) || math.IsInf(rs, 0) {
		return 0, newError(ErrCodeCallFailed, "engine returned non-finite resolution", nil)
	}
	return rs, nil
}
