package engineclient

import "math"

const (
	P4PressureForward int32 = 1
	P4PressureInverse int32 = 2
)

// P4JamesMartinInput mirrors C struct GcP4JamesMartinInput (SI units).
type P4JamesMartinInput struct {
	ColumnLengthM    float64 `json:"column_length_m"`
	InletPressurePa  float64 `json:"inlet_pressure_pa"`
	OutletPressurePa float64 `json:"outlet_pressure_pa"`
	OutletVelocityMS float64 `json:"outlet_velocity_m_s"`
}

// P4JamesMartinResult mirrors C struct GcP4JamesMartinResult (SI units).
type P4JamesMartinResult struct {
	PressureRatio      float64 `json:"pressure_ratio"`
	CompressibilityJ   float64 `json:"compressibility_j"`
	AvgVelocityMS      float64 `json:"avg_velocity_m_s"`
	CorrectedDeadTimeS float64 `json:"corrected_dead_time_s"`
}

// P4PressureDropInput mirrors C struct GcP4PressureDropInput (SI units).
type P4PressureDropInput struct {
	ColumnLengthM    float64 `json:"column_length_m"`
	InnerDiameterM   float64 `json:"inner_diameter_m"`
	ViscosityPaS     float64 `json:"viscosity_pa_s"`
	AvgVelocityMS    float64 `json:"avg_velocity_m_s"`
	InletPressurePa  float64 `json:"inlet_pressure_pa"`
	OutletPressurePa float64 `json:"outlet_pressure_pa"`
	Mode             int32   `json:"mode"`
	Reserved         int32   `json:"-"`
}

// P4PressureDropResult mirrors C struct GcP4PressureDropResult (SI units).
type P4PressureDropResult struct {
	PressureDropPa           float64 `json:"pressure_drop_pa"`
	InletPressurePa          float64 `json:"inlet_pressure_pa"`
	OutletVelocityMS         float64 `json:"outlet_velocity_m_s"`
	CompressibilityJ         float64 `json:"compressibility_j"`
	AvgVelocityMS            float64 `json:"avg_velocity_m_s"`
	IncompressibleVelocityMS float64 `json:"incompressible_velocity_m_s"`
}

// P4KovatsInput mirrors C struct GcP4KovatsInput (SI units).
type P4KovatsInput struct {
	AlkaneCarbonN     int32   `json:"alkane_carbon_n"`
	Reserved          int32   `json:"-"`
	AdjustedTrNS      float64 `json:"adjusted_tr_n_s"`
	AdjustedTrN1S     float64 `json:"adjusted_tr_n1_s"`
	AdjustedTrTargetS float64 `json:"adjusted_tr_target_s"`
}

// P4RetentionInput mirrors C struct GcP4RetentionInput (SI units).
type P4RetentionInput struct {
	ColumnLengthM    float64 `json:"column_length_m"`
	InletPressurePa  float64 `json:"inlet_pressure_pa"`
	OutletPressurePa float64 `json:"outlet_pressure_pa"`
	OutletVelocityMS float64 `json:"outlet_velocity_m_s"`
	CapacityFactor   float64 `json:"capacity_factor"`
}

// P4RetentionResult mirrors C struct GcP4RetentionResult (SI units).
type P4RetentionResult struct {
	PressureRatio      float64 `json:"pressure_ratio"`
	CompressibilityJ   float64 `json:"compressibility_j"`
	AvgVelocityMS      float64 `json:"avg_velocity_m_s"`
	CorrectedDeadTimeS float64 `json:"corrected_dead_time_s"`
	AdjustedRetentionS float64 `json:"adjusted_retention_s"`
	RetentionTimeS     float64 `json:"retention_time_s"`
}

// P4KovatsInvertInput mirrors C struct GcP4KovatsInvertInput (SI units).
type P4KovatsInvertInput struct {
	AlkaneCarbonN int32   `json:"alkane_carbon_n"`
	Reserved      int32   `json:"-"`
	KovatsIndex   float64 `json:"kovats_index"`
	AdjustedTrNS  float64 `json:"adjusted_tr_n_s"`
	AdjustedTrN1S float64 `json:"adjusted_tr_n1_s"`
	DeadTimeS     float64 `json:"dead_time_s"`
}

// P4KovatsInvertResult mirrors C struct GcP4KovatsInvertResult (SI units).
type P4KovatsInvertResult struct {
	InterpolationFraction float64 `json:"interpolation_fraction"`
	AdjustedTrTargetS     float64 `json:"adjusted_tr_target_s"`
	RetentionTimeS        float64 `json:"retention_time_s"`
}

// P4LriInvertInput mirrors C struct GcP4LriInvertInput (SI units).
type P4LriInvertInput struct {
	AlkaneCarbonN int32   `json:"alkane_carbon_n"`
	Reserved      int32   `json:"-"`
	LriIndex      float64 `json:"lri_index"`
	TrNS          float64 `json:"tr_n_s"`
	TrN1S         float64 `json:"tr_n1_s"`
}

func (in P4JamesMartinInput) Validate() error {
	for _, v := range []float64{in.ColumnLengthM, in.InletPressurePa, in.OutletPressurePa, in.OutletVelocityMS} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "James-Martin 修正输入包含 NaN/Inf：非有限数值无法计算压力比与压缩因子 j；正确范围：所有参数均须为有限正数", nil)
		}
	}
	if in.ColumnLengthM <= 0 {
		return newError(ErrCodeOutOfRange, "柱长 column_length_m 必须是正数：零或负柱长没有物理意义，且修正死时间 tM=L/ū 无法计算；正确范围：> 0 m", nil)
	}
	if in.OutletPressurePa <= 0 {
		return newError(ErrCodeOutOfRange, "出口绝对压力 outlet_pressure_pa 必须是正数：绝对压力不能为零或负，否则压力比 P=Pi/Po 会除零；正确范围：> 0 Pa", nil)
	}
	if in.InletPressurePa < in.OutletPressurePa {
		return newError(ErrCodeOutOfRange, "入口绝对压力 inlet_pressure_pa 不能小于出口压力 outlet_pressure_pa：否则会产生倒流，James-Martin 正向流动修正不适用；正确范围：Pi >= Po（单位：Pa）", nil)
	}
	if in.OutletVelocityMS <= 0 {
		return newError(ErrCodeOutOfRange, "出口线速度 outlet_velocity_m_s 必须是正数：零或负流速会导致平均线速度 ū=u0·j 与死时间 tM=L/ū 无效；正确范围：> 0 m/s", nil)
	}
	return nil
}

func (in P4PressureDropInput) Validate() error {
	for _, v := range []float64{in.ColumnLengthM, in.InnerDiameterM, in.ViscosityPaS, in.AvgVelocityMS, in.InletPressurePa, in.OutletPressurePa} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "压降模型输入包含 NaN/Inf：非有限数值会导致压降或流速计算失效；正确范围：所有参数均须为有限实数", nil)
		}
	}
	if in.ColumnLengthM <= 0 || in.InnerDiameterM <= 0 || in.ViscosityPaS <= 0 {
		return newError(ErrCodeOutOfRange, "柱长、内径与载气黏度均须为正数：三者是毛细管层流压降 Δp=32ηLū/dc² 的基本物理量，零或负值会导致除零或无意义结果；正确范围：L > 0 m、dc > 0 m、η > 0 Pa·s", nil)
	}
	switch in.Mode {
	case P4PressureForward:
		if in.AvgVelocityMS <= 0 || in.OutletPressurePa < 0 {
			return newError(ErrCodeOutOfRange, "正向压降模式参数无效：需正向平均线速度以计算压降，且出口绝对压力不能为负；正确范围：avg_velocity_m_s > 0 m/s 且 outlet_pressure_pa >= 0 Pa", nil)
		}
	case P4PressureInverse:
		if in.OutletPressurePa <= 0 || in.InletPressurePa < in.OutletPressurePa {
			return newError(ErrCodeOutOfRange, "反向流速模式压力参数无效：出口绝对压力须为正且入口压力不低于出口压力，否则会发生除零或倒流；正确范围：Po > 0 Pa 且 Pi >= Po", nil)
		}
	default:
		return newError(ErrCodeOutOfRange, "压降计算模式 mode 无效：仅支持正向压降或反向反推流速两种模式；正确范围：1（正向）或 2（反向）", nil)
	}
	return nil
}

func (in P4KovatsInput) Validate() error {
	for _, v := range []float64{in.AdjustedTrNS, in.AdjustedTrN1S, in.AdjustedTrTargetS} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "Kovats 保留指数输入包含 NaN/Inf：非有限调整保留时间无法取对数计算保留指数；正确范围：所有 tR' 均须为有限正数", nil)
		}
	}
	if in.AlkaneCarbonN < 1 || in.AdjustedTrNS <= 0 || in.AdjustedTrN1S <= in.AdjustedTrNS || in.AdjustedTrTargetS <= 0 {
		return newError(ErrCodeOutOfRange, "调整保留时间 tR' 顺序或符号无效：对数插值要求 tR' 严格为正且高碳数烷烃出峰晚于低碳数烷烃；正确范围：n >= 1 且 0 < tR'(n) < tR'(n+1)", nil)
	}
	if in.AdjustedTrTargetS < in.AdjustedTrNS || in.AdjustedTrTargetS > in.AdjustedTrN1S {
		return newError(ErrCodeOutOfRange, "目标组分调整保留时间落在相邻正构烷烃区间之外：等温 Kovats 保留指数仅在相邻烷烃区间内插有效，外推会产生较大偏差；正确范围：tR'(n) <= tR'(x) <= tR'(n+1)", nil)
	}
	return nil
}

func (in P4RetentionInput) Validate() error {
	if math.IsNaN(in.CapacityFactor) || math.IsInf(in.CapacityFactor, 0) {
		return newError(ErrCodeInvalidInput, "容量因子 capacity_factor 必须为有限数值：非有限 k' 无法计算修正保留时间；正确范围：>= 0 的有限实数", nil)
	}
	if in.CapacityFactor < 0 {
		return newError(ErrCodeOutOfRange, "容量因子 capacity_factor 不能为负：k' 是分配比，负值不存在且 tR=tM(1+k') 会算出比死时间还短的保留时间；正确范围：>= 0", nil)
	}
	return P4JamesMartinInput{
		ColumnLengthM:    in.ColumnLengthM,
		InletPressurePa:  in.InletPressurePa,
		OutletPressurePa: in.OutletPressurePa,
		OutletVelocityMS: in.OutletVelocityMS,
	}.Validate()
}

func (in P4KovatsInvertInput) Validate() error {
	for _, v := range []float64{in.KovatsIndex, in.AdjustedTrNS, in.AdjustedTrN1S, in.DeadTimeS} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "等温 Kovats 反推输入包含 NaN/Inf：非有限数值无法执行对数反插值；正确范围：所有数值须为有限实数", nil)
		}
	}
	if in.AlkaneCarbonN < 1 || in.KovatsIndex < 100.0 || in.AdjustedTrNS <= 0 || in.AdjustedTrN1S <= in.AdjustedTrNS || in.DeadTimeS < 0 {
		return newError(ErrCodeOutOfRange, "等温 Kovats 反推参数越界：碳数须 >= 1、指数须 >= 100、标尺调整保留时间须严格递增且为正、死时间不能为负；正确范围：n >= 1、I >= 100、0 < tR'(n) < tR'(n+1)、tM >= 0 s", nil)
	}
	low := 100.0 * float64(in.AlkaneCarbonN)
	high := 100.0 * float64(in.AlkaneCarbonN+1)
	if in.KovatsIndex < low-1e-12 || in.KovatsIndex > high+1e-12 {
		return newError(ErrCodeOutOfRange, "目标 Kovats 指数超出相邻正构烷烃括号范围：只允许在 [100n, 100(n+1)] 内插，不可外推；正确范围：100n <= I <= 100(n+1)", nil)
	}
	return nil
}

func (in P4LriInvertInput) Validate() error {
	for _, v := range []float64{in.LriIndex, in.TrNS, in.TrN1S} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "程序升温 LRI 反推输入包含 NaN/Inf：非有限数值无法执行线性反插值；正确范围：所有数值须为有限实数", nil)
		}
	}
	if in.AlkaneCarbonN < 1 || in.LriIndex < 100.0 || in.TrNS <= 0 || in.TrN1S <= in.TrNS {
		return newError(ErrCodeOutOfRange, "程序升温 LRI 反推参数越界：碳数须 >= 1、指数须 >= 100、标尺保留时间须严格递增且为正；正确范围：n >= 1、I^T >= 100、0 < tR(n) < tR(n+1)", nil)
	}
	low := 100.0 * float64(in.AlkaneCarbonN)
	high := 100.0 * float64(in.AlkaneCarbonN+1)
	if in.LriIndex < low-1e-12 || in.LriIndex > high+1e-12 {
		return newError(ErrCodeOutOfRange, "目标 LRI 指数超出相邻正构烷烃括号范围：只允许在 [100n, 100(n+1)] 内插，不可外推；正确范围：100n <= I^T <= 100(n+1)", nil)
	}
	return nil
}

func (c *Client) ComputeP4JamesMartin(in P4JamesMartinInput) (P4JamesMartinResult, error) {
	if err := in.Validate(); err != nil {
		return P4JamesMartinResult{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return P4JamesMartinResult{}, c.lastErr
		}
		return P4JamesMartinResult{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	res, err := c.loader.ComputeP4JamesMartin(in)
	if err != nil {
		return P4JamesMartinResult{}, asEngineError(err, ErrCodeCallFailed)
	}
	return res, nil
}

func (c *Client) ComputeP4PressureDrop(in P4PressureDropInput) (P4PressureDropResult, error) {
	if err := in.Validate(); err != nil {
		return P4PressureDropResult{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return P4PressureDropResult{}, c.lastErr
		}
		return P4PressureDropResult{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	res, err := c.loader.ComputeP4PressureDrop(in)
	if err != nil {
		return P4PressureDropResult{}, asEngineError(err, ErrCodeCallFailed)
	}
	return res, nil
}

func (c *Client) ComputeP4KovatsIndex(in P4KovatsInput) (float64, error) {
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
	idx, err := c.loader.ComputeP4KovatsIndex(in)
	if err != nil {
		return 0, asEngineError(err, ErrCodeCallFailed)
	}
	return idx, nil
}

func (c *Client) ComputeP4RetentionCorrected(in P4RetentionInput) (P4RetentionResult, error) {
	if err := in.Validate(); err != nil {
		return P4RetentionResult{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return P4RetentionResult{}, c.lastErr
		}
		return P4RetentionResult{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	res, err := c.loader.ComputeP4RetentionCorrected(in)
	if err != nil {
		return P4RetentionResult{}, asEngineError(err, ErrCodeCallFailed)
	}
	return res, nil
}

func (c *Client) ComputeP4KovatsInvert(in P4KovatsInvertInput) (P4KovatsInvertResult, error) {
	if err := in.Validate(); err != nil {
		return P4KovatsInvertResult{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return P4KovatsInvertResult{}, c.lastErr
		}
		return P4KovatsInvertResult{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	res, err := c.loader.ComputeP4KovatsInvert(in)
	if err != nil {
		return P4KovatsInvertResult{}, asEngineError(err, ErrCodeCallFailed)
	}
	return res, nil
}

func (c *Client) ComputeP4LriInvert(in P4LriInvertInput) (float64, error) {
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
	tr, err := c.loader.ComputeP4LriInvert(in)
	if err != nil {
		return 0, asEngineError(err, ErrCodeCallFailed)
	}
	return tr, nil
}
