package engineclient

import "math"

const (
	TpMaxRamps     = 8
	TpMaxDurationS = 14400.0
	TpGasConstantR = 8.314462618
)

// TpRampSegment mirrors C struct GcTpRampSegment (SI units).
type TpRampSegment struct {
	RampRateKPerMin float64 `json:"ramp_rate_k_per_min"`
	TargetTempK     float64 `json:"target_temp_k"`
}

// TpProgram mirrors C struct GcTpProgram (no cooling segments; total duration derived).
type TpProgram struct {
	InitialTempK float64         `json:"initial_temp_k"`
	InitialHoldS float64         `json:"initial_hold_s"`
	Ramps        []TpRampSegment `json:"ramps"`
	FinalHoldS   float64         `json:"final_hold_s"`
}

// TpVanTHoffParams mirrors C struct GcTpVanTHoffParams (SI units).
type TpVanTHoffParams struct {
	RefTempK      float64 `json:"ref_temp_k"`
	RefKPrime     float64 `json:"ref_k_prime"`
	DeltaHJPerMol float64 `json:"delta_h_j_per_mol"`
	HasParams     int32   `json:"has_params"`
	Reserved      int32   `json:"-"`
}

// TpSimulationInput mirrors C struct GcTpSimulationInput (SI units).
type TpSimulationInput struct {
	ColumnLengthM       float64          `json:"column_length_m"`
	InnerDiameterM      float64          `json:"inner_diameter_m"`
	InletPressurePa     float64          `json:"inlet_pressure_pa"`
	OutletPressurePa    float64          `json:"outlet_pressure_pa"`
	RefTempK            float64          `json:"ref_temp_k"`
	RefViscosityPaS     float64          `json:"ref_viscosity_pa_s"`
	RefOutletVelocityMS float64          `json:"ref_outlet_velocity_m_s"`
	RefGolayBM2S        float64          `json:"ref_golay_b_m2_s"`
	RefGolayCS          float64          `json:"ref_golay_c_s"`
	IntegrationStepS    float64          `json:"integration_step_s"`
	VanTHoff            TpVanTHoffParams `json:"van_t_hoff"`
	Program             TpProgram        `json:"program"`
}

// TpSimulationResult mirrors C struct GcTpSimulationResult (SI units).
type TpSimulationResult struct {
	TotalProgramDurationS float64 `json:"total_program_duration_s"`
	RetentionTimeS        float64 `json:"retention_time_s"`
	ElutionTempK          float64 `json:"elution_temp_k"`
	KPrimeAtElution       float64 `json:"k_prime_at_elution"`
	AvgVelocityAtEluteMS  float64 `json:"avg_velocity_at_elution_m_s"`
	CompressibilityJ      float64 `json:"compressibility_j"`
	PlateHeightM          float64 `json:"plate_height_m"`
	PlateNumber           float64 `json:"plate_number"`
	SigmaS                float64 `json:"sigma_s"`
	PeakWidthBaseS        float64 `json:"peak_width_base_s"`
	PeakWidthHalfS        float64 `json:"peak_width_half_s"`
}

type cTpRampSegment struct {
	RampRateKPerMin float64
	TargetTempK     float64
}

type cTpProgram struct {
	InitialTempK float64
	InitialHoldS float64
	NumRamps     uint64
	Ramps        [TpMaxRamps]cTpRampSegment
	FinalHoldS   float64
}

type cTpSimulationInput struct {
	ColumnLengthM       float64
	InnerDiameterM      float64
	InletPressurePa     float64
	OutletPressurePa    float64
	RefTempK            float64
	RefViscosityPaS     float64
	RefOutletVelocityMS float64
	RefGolayBM2S        float64
	RefGolayCS          float64
	IntegrationStepS    float64
	VanTHoff            TpVanTHoffParams
	Program             cTpProgram
}

func toCProgram(p TpProgram) cTpProgram {
	out := cTpProgram{
		InitialTempK: p.InitialTempK,
		InitialHoldS: p.InitialHoldS,
		NumRamps:     uint64(len(p.Ramps)),
		FinalHoldS:   p.FinalHoldS,
	}
	for i := 0; i < len(p.Ramps) && i < TpMaxRamps; i++ {
		out.Ramps[i] = cTpRampSegment{
			RampRateKPerMin: p.Ramps[i].RampRateKPerMin,
			TargetTempK:     p.Ramps[i].TargetTempK,
		}
	}
	return out
}

func (p TpProgram) Validate() error {
	if math.IsNaN(p.InitialTempK) || math.IsInf(p.InitialTempK, 0) ||
		math.IsNaN(p.InitialHoldS) || math.IsInf(p.InitialHoldS, 0) ||
		math.IsNaN(p.FinalHoldS) || math.IsInf(p.FinalHoldS, 0) {
		return newError(ErrCodeInvalidInput, "温度程序包含 NaN/Inf：非有限温度或保留时间无法生成温度曲线；正确范围：有限实数", nil)
	}
	if p.InitialTempK <= 0 {
		return newError(ErrCodeOutOfRange, "初始温度 initial_temp_k 必须为正数：开尔文零度是绝对零度，零或负温度不存在；正确范围：> 0 K", nil)
	}
	if p.InitialHoldS < 0 || p.FinalHoldS < 0 {
		return newError(ErrCodeOutOfRange, "保留时间不能为负：恒温保留时长代表持续时间，负值没有物理意义；正确范围：>= 0 s", nil)
	}
	if len(p.Ramps) > TpMaxRamps {
		return newError(ErrCodeOutOfRange, "升温段数超过上限：单条温度程序最多支持 8 个升温段；正确范围：0 到 8 段", nil)
	}

	curT := p.InitialTempK
	totalS := p.InitialHoldS + p.FinalHoldS
	for i, r := range p.Ramps {
		if math.IsNaN(r.RampRateKPerMin) || math.IsInf(r.RampRateKPerMin, 0) ||
			math.IsNaN(r.TargetTempK) || math.IsInf(r.TargetTempK, 0) {
			return newError(ErrCodeInvalidInput, "升温段参数包含 NaN/Inf：非有限升温速率或目标温度无法计算；正确范围：有限实数", nil)
		}
		if r.RampRateKPerMin < 0 {
			return newError(ErrCodeOutOfRange, "升温速率 ramp_rate_k_per_min 不能为负：P4.3 仅支持升温（速率 >= 0）与保留，不支持负斜率降温；正确范围：>= 0 K/min", nil)
		}
		if r.TargetTempK < curT || r.TargetTempK <= 0 {
			return newError(ErrCodeOutOfRange, "升温段目标温度低于当前温度：P4.3 仅支持升温段，目标温度不得低于前一段结束温度；正确范围：>= 当前温度且 > 0 K", nil)
		}
		dT := r.TargetTempK - curT
		if dT > 0 {
			if r.RampRateKPerMin == 0 {
				return newError(ErrCodeOutOfRange, "升温速率为零但目标温度高于当前温度：零速率无法在有限时间内达到更高温度；正确范围：ramp_rate_k_per_min > 0 K/min", nil)
			}
			totalS += dT / (r.RampRateKPerMin / 60.0)
		}
		curT = r.TargetTempK
		_ = i
	}

	if math.IsNaN(totalS) || math.IsInf(totalS, 0) || totalS <= 0 || totalS > TpMaxDurationS {
		return newError(ErrCodeOutOfRange, "温度程序总时长超出允许范围：总时长须为正且不超过 14400 s（4 小时）；正确范围：0 < 总时长 <= 14400 s", nil)
	}
	return nil
}

func (v TpVanTHoffParams) Validate() error {
	if v.HasParams == 0 {
		return newError(ErrCodeOutOfRange, "缺少 van 't Hoff 热力学参数：程序升温下无法推算组分随温度变化的 k'(T)，库组分暂无数据时不可编造参数；正确范围：提供 ref_temp_k > 0、ref_k_prime >= 0 与有限 delta_h_j_per_mol", nil)
	}
	if math.IsNaN(v.RefTempK) || math.IsInf(v.RefTempK, 0) ||
		math.IsNaN(v.RefKPrime) || math.IsInf(v.RefKPrime, 0) ||
		math.IsNaN(v.DeltaHJPerMol) || math.IsInf(v.DeltaHJPerMol, 0) {
		return newError(ErrCodeInvalidInput, "van 't Hoff 参数包含 NaN/Inf：非有限数值无法计算 ln k'(T)；正确范围：有限实数", nil)
	}
	if v.RefTempK <= 0 || v.RefKPrime < 0 {
		return newError(ErrCodeOutOfRange, "van 't Hoff 参考温度或参考 k' 无效：参考温度须大于绝对零度且参考容量因子不能为负；正确范围：ref_temp_k > 0 K、ref_k_prime >= 0", nil)
	}
	return nil
}

func (in TpSimulationInput) Validate() error {
	if err := in.Program.Validate(); err != nil {
		return err
	}
	if err := in.VanTHoff.Validate(); err != nil {
		return err
	}
	vals := []float64{
		in.ColumnLengthM, in.InnerDiameterM, in.InletPressurePa, in.OutletPressurePa,
		in.RefTempK, in.RefViscosityPaS, in.RefOutletVelocityMS, in.RefGolayBM2S, in.RefGolayCS,
		in.IntegrationStepS,
	}
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "程序升温仿真输入包含 NaN/Inf：非有限物理量会导致数值积分失效；正确范围：有限实数", nil)
		}
	}
	if in.ColumnLengthM <= 0 || in.InnerDiameterM <= 0 || in.OutletPressurePa <= 0 ||
		in.InletPressurePa < in.OutletPressurePa || in.RefTempK <= 0 ||
		in.RefViscosityPaS <= 0 || in.RefOutletVelocityMS <= 0 ||
		in.RefGolayBM2S <= 0 || in.RefGolayCS <= 0 || in.IntegrationStepS <= 0 {
		return newError(ErrCodeOutOfRange, "程序升温仿真参数越界：柱长、内径、出口压、参考温度/黏度/线速度/Golay B,C 与积分步长均须为正，且 Pi >= Po；正确范围：正有限数且 Pi >= Po", nil)
	}
	return nil
}

func (c *Client) TpTotalDuration(prog TpProgram) (float64, error) {
	if err := prog.Validate(); err != nil {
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
	return c.loader.TpTotalDuration(prog)
}

func (c *Client) TpEvalTemperature(prog TpProgram, timeS float64) (float64, error) {
	if err := prog.Validate(); err != nil {
		return 0, err
	}
	if math.IsNaN(timeS) || math.IsInf(timeS, 0) {
		return 0, newError(ErrCodeInvalidInput, "查询时刻 time_s 必须为有限数值；正确范围：有限实数（单位：s）", nil)
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return 0, c.lastErr
		}
		return 0, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	return c.loader.TpEvalTemperature(prog, timeS)
}

func (c *Client) TpVanTHoff(vth TpVanTHoffParams, tempK float64) (float64, error) {
	if err := vth.Validate(); err != nil {
		return 0, err
	}
	if math.IsNaN(tempK) || math.IsInf(tempK, 0) || tempK <= 0 {
		return 0, newError(ErrCodeOutOfRange, "查询温度 temp_k 必须为正数：开尔文温度须大于绝对零度；正确范围：> 0 K", nil)
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return 0, c.lastErr
		}
		return 0, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	return c.loader.TpVanTHoff(vth, tempK)
}

func (c *Client) TpSimulatePeak(in TpSimulationInput) (TpSimulationResult, error) {
	if err := in.Validate(); err != nil {
		return TpSimulationResult{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return TpSimulationResult{}, c.lastErr
		}
		return TpSimulationResult{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	return c.loader.TpSimulatePeak(in)
}
