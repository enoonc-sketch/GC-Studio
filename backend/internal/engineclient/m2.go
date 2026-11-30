package engineclient

import "math"

// M2TcdConfig mirrors C struct GcM2TcdConfig (concentration-sensitive, SI units).
type M2TcdConfig struct {
	CarrierThermalCondWMK   float64 `json:"carrier_thermal_cond_w_m_k"`
	ComponentThermalCondWMK float64 `json:"component_thermal_cond_w_m_k"`
	TcdSensitivityPerWMK    float64 `json:"tcd_sensitivity_per_w_m_k"`
	TimeConstantTauS        float64 `json:"time_constant_tau_s"`
	BaselineOffsetMolMol    float64 `json:"baseline_offset_mol_mol"`
	BaselineDriftMolMolPerS float64 `json:"baseline_drift_mol_mol_per_s"`
	SaturationLimitMolMol   float64 `json:"saturation_limit_mol_mol"`
}

// M2FidConfig mirrors C struct GcM2FidConfig (mass-flow-sensitive, SI units).
type M2FidConfig struct {
	CarrierMassFlowKgS    float64 `json:"carrier_mass_flow_kg_s"`
	EffectiveCarbonNumber float64 `json:"effective_carbon_number"`
	FidCarbonFactorPerECN float64 `json:"fid_carbon_factor_per_ecn"`
	TimeConstantTauS      float64 `json:"time_constant_tau_s"`
	BaselineOffsetKgS     float64 `json:"baseline_offset_kg_s"`
	BaselineDriftKgSPerS  float64 `json:"baseline_drift_kg_s_per_s"`
	SaturationLimitKgS    float64 `json:"saturation_limit_kg_s"`
}

// M2DetectorStats mirrors C struct GcM2DetectorStats.
type M2DetectorStats struct {
	SaturatedCount uint64  `json:"saturated_count"`
	Saturated      int32   `json:"saturated"`
	Reserved       int32   `json:"-"`
	PeakOutputMax  float64 `json:"peak_output_max"`
	EffectiveGain  float64 `json:"effective_gain"`
}

// Validate checks finiteness and physical domain constraints for M2TcdConfig.
func (cfg M2TcdConfig) Validate() error {
	vals := []float64{
		cfg.CarrierThermalCondWMK,
		cfg.ComponentThermalCondWMK,
		cfg.TcdSensitivityPerWMK,
		cfg.TimeConstantTauS,
		cfg.BaselineOffsetMolMol,
		cfg.BaselineDriftMolMolPerS,
		cfg.SaturationLimitMolMol,
	}
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "TCD 检测器配置包含 NaN/Inf：非有限参数会导致响应曲线计算失效；正确范围：所有参数均须为有限实数", nil)
		}
	}
	if cfg.CarrierThermalCondWMK <= 0 || cfg.ComponentThermalCondWMK <= 0 {
		return newError(ErrCodeOutOfRange, "TCD 热导率参数必须为正：热导率是物质传热属性，零或负值没有物理意义；正确范围：> 0 W/(m·K)", nil)
	}
	if cfg.TcdSensitivityPerWMK <= 0 {
		return newError(ErrCodeOutOfRange, "TCD 灵敏度 tcd_sensitivity_per_w_m_k 必须为正：零或负灵敏度会导致信号消失或极性反转；正确范围：> 0 (m·K)/W", nil)
	}
	if cfg.TimeConstantTauS < 0 {
		return newError(ErrCodeOutOfRange, "TCD 时间常数 time_constant_tau_s 不能为负：负时间常数会导致一阶滞后指数项 exp(-dt/tau) 发散失稳；正确范围：>= 0 s", nil)
	}
	if cfg.SaturationLimitMolMol <= 0 {
		return newError(ErrCodeOutOfRange, "TCD 饱和上限 saturation_limit_mol_mol 必须为正：零或负上限会导致信号被错误钳制；正确范围：> 0 mol/mol", nil)
	}
	return nil
}

// Validate checks finiteness and physical domain constraints for M2FidConfig.
func (cfg M2FidConfig) Validate() error {
	vals := []float64{
		cfg.CarrierMassFlowKgS,
		cfg.EffectiveCarbonNumber,
		cfg.FidCarbonFactorPerECN,
		cfg.TimeConstantTauS,
		cfg.BaselineOffsetKgS,
		cfg.BaselineDriftKgSPerS,
		cfg.SaturationLimitKgS,
	}
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "FID 检测器配置包含 NaN/Inf：非有限参数会导致质量流响应计算失效；正确范围：所有参数均须为有限实数", nil)
		}
	}
	if cfg.CarrierMassFlowKgS <= 0 {
		return newError(ErrCodeOutOfRange, "FID 载气质量流 carrier_mass_flow_kg_s 必须为正：FID 为质量流量型检测器，零或负质量流无法产生正向碳质量流响应；正确范围：> 0 kg/s", nil)
	}
	if cfg.EffectiveCarbonNumber <= 0 {
		return newError(ErrCodeOutOfRange, "FID 有效碳数 effective_carbon_number 必须为正：零或负有效碳数无法计算碳离子化响应；正确范围：> 0", nil)
	}
	if cfg.FidCarbonFactorPerECN <= 0 {
		return newError(ErrCodeOutOfRange, "FID 碳响应系数 fid_carbon_factor_per_ecn 必须为正：零或负系数没有物理意义；正确范围：> 0", nil)
	}
	if cfg.TimeConstantTauS < 0 {
		return newError(ErrCodeOutOfRange, "FID 时间常数 time_constant_tau_s 不能为负：负时间常数会导致一阶滞后指数项 exp(-dt/tau) 发散失稳；正确范围：>= 0 s", nil)
	}
	if cfg.SaturationLimitKgS <= 0 {
		return newError(ErrCodeOutOfRange, "FID 饱和上限 saturation_limit_kg_s 必须为正：零或负上限会导致信号被错误钳制；正确范围：> 0 kg/s", nil)
	}
	return nil
}

// ApplyM2TCD applies the concentration-sensitive TCD model into Go-allocated outResponse.
func (c *Client) ApplyM2TCD(cfg M2TcdConfig, timeS, moleFractionMolMol, outResponseMolMol []float64) (M2DetectorStats, error) {
	if err := cfg.Validate(); err != nil {
		return M2DetectorStats{}, err
	}
	if len(timeS) < 2 || len(moleFractionMolMol) != len(timeS) || len(outResponseMolMol) != len(timeS) {
		return M2DetectorStats{}, newError(ErrCodeOutOfRange, "TCD 输入输出数组长度无效：时间轴、摩尔分数与输出缓冲必须等长且至少 2 个点才能计算一阶滞后；正确范围：长度一致且 >= 2", nil)
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return M2DetectorStats{}, c.lastErr
		}
		return M2DetectorStats{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}

	stats, err := c.loader.ApplyM2TCD(cfg, timeS, moleFractionMolMol, outResponseMolMol)
	if err != nil {
		return M2DetectorStats{}, asEngineError(err, ErrCodeCallFailed)
	}
	return stats, nil
}

// ApplyM2FID applies the mass-flow-sensitive FID model into Go-allocated outResponse.
func (c *Client) ApplyM2FID(cfg M2FidConfig, timeS, massFractionKgKg, outResponseKgS []float64) (M2DetectorStats, error) {
	if err := cfg.Validate(); err != nil {
		return M2DetectorStats{}, err
	}
	if len(timeS) < 2 || len(massFractionKgKg) != len(timeS) || len(outResponseKgS) != len(timeS) {
		return M2DetectorStats{}, newError(ErrCodeOutOfRange, "FID 输入输出数组长度无效：时间轴、质量分数与输出缓冲必须等长且至少 2 个点才能计算一阶滞后；正确范围：长度一致且 >= 2", nil)
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return M2DetectorStats{}, c.lastErr
		}
		return M2DetectorStats{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}

	stats, err := c.loader.ApplyM2FID(cfg, timeS, massFractionKgKg, outResponseKgS)
	if err != nil {
		return M2DetectorStats{}, asEngineError(err, ErrCodeCallFailed)
	}
	return stats, nil
}
