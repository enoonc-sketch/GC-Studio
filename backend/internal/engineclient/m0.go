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
			return newError(ErrCodeInvalidInput, "M0 输入参数包含 NaN/Inf：非有限数值会破坏经典色谱公式计算并产生无效结果；正确范围：所有物理量均须为有限实数", nil)
		}
	}
	if in.ColumnLengthM <= 0 {
		return newError(ErrCodeOutOfRange, "柱长 column_length_m 必须是正数：柱长是物理长度，零或负值没有意义，且死时间 tM=L/u 和理论塔板数 N=L/H 无法计算；正确范围：> 0 m", nil)
	}
	if in.LinearVelocityMS <= 0 {
		return newError(ErrCodeOutOfRange, "线速度 linear_velocity_m_s 必须是正数：零或负流速会导致死时间 tM=L/u 与 Van Deemter 项 B/u 出现除零或负时间；正确范围：> 0 m/s", nil)
	}
	if in.VanDeemterAM < 0 {
		return newError(ErrCodeOutOfRange, "涡流扩散项 van_deemter_a_m 不能为负：涡流扩散只会增加谱带展宽，负值没有物理意义；正确范围：>= 0 m", nil)
	}
	if in.VanDeemterBM2S <= 0 {
		return newError(ErrCodeOutOfRange, "纵向扩散项 van_deemter_b_m2_s 必须是正数：零或负值会导致最优线速度 u_opt=√(B/C) 无法求得有效正值；正确范围：> 0 m²/s", nil)
	}
	if in.VanDeemterCS <= 0 {
		return newError(ErrCodeOutOfRange, "传质阻力项 van_deemter_c_s 必须是正数：零或负值会导致最优线速度 u_opt=√(B/C) 出现除零或虚数；正确范围：> 0 s", nil)
	}
	if in.CapacityFactor < 0 {
		return newError(ErrCodeOutOfRange, "容量因子 capacity_factor 不能为负：k' 是组分在固定相与流动相中的分配比，负值不存在且 tR=tM(1+k') 会算出比死时间还短的保留时间；正确范围：>= 0", nil)
	}
	if in.PeakAreaSignalS < 0 {
		return newError(ErrCodeOutOfRange, "峰面积 peak_area_signal_s 不能为负：峰面积代表组分进样总量，负面积没有物理意义；正确范围：>= 0", nil)
	}
	if in.SampleIntervalS <= 0 {
		return newError(ErrCodeOutOfRange, "采样间隔 sample_interval_s 必须是正数：零或负步长无法生成有效采样网格；正确范围：> 0 s", nil)
	}
	if in.FlowMode != FlowModeConstantFlow && in.FlowMode != FlowModeConstantPressure {
		return newError(ErrCodeOutOfRange, "流控模式 flow_mode 无效：仅支持恒流或恒压工况；正确范围：1（恒流）或 2（恒压）", nil)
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
			return newError(ErrCodeInvalidInput, "分离度输入包含 NaN/Inf：非有限数值无法计算分离度 Rs；正确范围：所有保留时间与峰宽均须为有限正数", nil)
		}
		if v <= 0 {
			return newError(ErrCodeOutOfRange, "分离度输入的保留时间或基线峰宽非正：零或负峰宽会导致 Rs=2|tR2-tR1|/(wb1+wb2) 出现除零或无物理意义的分离度；正确范围：所有 tR 与 wb 均须 > 0 s", nil)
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
