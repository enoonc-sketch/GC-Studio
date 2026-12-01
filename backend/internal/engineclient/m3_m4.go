package engineclient

import "math"

const (
	M3ColumnCapillaryWCOT int32 = 1
	M3ColumnPacked        int32 = 2
)

// M3FullerInput mirrors C struct GcM3FullerInput (SI units).
type M3FullerInput struct {
	TemperatureK           float64 `json:"temperature_k"`
	PressurePa             float64 `json:"pressure_pa"`
	CarrierMolarMassKgMol  float64 `json:"carrier_molar_mass_kg_mol"`
	SoluteMolarMassKgMol   float64 `json:"solute_molar_mass_kg_mol"`
	CarrierDiffusionVolCm3 float64 `json:"carrier_diffusion_vol_cm3"`
	SoluteDiffusionVolCm3  float64 `json:"solute_diffusion_vol_cm3"`
}

// M3PlateInput mirrors C struct GcM3PlateInput (SI units).
type M3PlateInput struct {
	ColumnGeometry          int32   `json:"column_geometry"`
	HasDs                   int32   `json:"has_ds"`
	ColumnLengthM           float64 `json:"column_length_m"`
	InnerDiameterM          float64 `json:"inner_diameter_m"`
	FilmThicknessM          float64 `json:"film_thickness_m"`
	ParticleDiameterM       float64 `json:"particle_diameter_m"`
	PackingLambda           float64 `json:"packing_lambda"`
	TortuosityGammaM        float64 `json:"tortuosity_gamma_m"`
	MobileDiffusivityM2S    float64 `json:"mobile_diffusivity_m2_s"`
	StationaryDiffusivityMS float64 `json:"stationary_diffusivity_m2_s"`
	CapacityFactor          float64 `json:"capacity_factor"`
	LinearVelocityMS        float64 `json:"linear_velocity_m_s"`
}

// M3PlateResult mirrors C struct GcM3PlateResult (SI units).
type M3PlateResult struct {
	EddyAM            float64 `json:"eddy_a_m"`
	LongitudinalBM2S  float64 `json:"longitudinal_b_m2_s"`
	MobileCmS         float64 `json:"mobile_cm_s"`
	StationaryCsS     float64 `json:"stationary_cs_s"`
	TotalCS           float64 `json:"total_c_s"`
	PlateHeightM      float64 `json:"plate_height_m"`
	PlateNumber       float64 `json:"plate_number"`
	OptimalVelocityMS float64 `json:"optimal_velocity_m_s"`
	MinPlateHeightM   float64 `json:"min_plate_height_m"`
}

// M4EmgPeakInput mirrors C struct GcM4EmgPeakInput (SI units).
type M4EmgPeakInput struct {
	RetentionTimeS  float64 `json:"retention_time_s"`
	SigmaS          float64 `json:"sigma_s"`
	TauS            float64 `json:"tau_s"`
	PeakAreaSignalS float64 `json:"peak_area_signal_s"`
}

// M4PeakAnalysis mirrors C struct GcM4PeakAnalysis (SI units).
type M4PeakAnalysis struct {
	AreaM0SignalS     float64 `json:"area_m0_signal_s"`
	MeanTimeM1S       float64 `json:"mean_time_m1_s"`
	VarianceMu2S2     float64 `json:"variance_mu2_s2"`
	EffectiveSigmaS   float64 `json:"effective_sigma_s"`
	Skewness          float64 `json:"skewness"`
	ApexTimeS         float64 `json:"apex_time_s"`
	ApexHeightSignal  float64 `json:"apex_height_signal"`
	AsymmetryFactorAs float64 `json:"asymmetry_factor_as"`
	TailingFactorTf   float64 `json:"tailing_factor_tf"`
}

func (in M3FullerInput) Validate() error {
	for _, v := range []float64{
		in.TemperatureK, in.PressurePa,
		in.CarrierMolarMassKgMol, in.SoluteMolarMassKgMol,
		in.CarrierDiffusionVolCm3, in.SoluteDiffusionVolCm3,
	} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "Fuller 扩散关联式输入包含 NaN/Inf：非有限物性无法计算气相扩散系数 Dm；正确范围：所有参数均须为有限正数", nil)
		}
		if v <= 0 {
			return newError(ErrCodeOutOfRange, "Fuller 扩散关联式输入必须为正数：温度、压力、分子量与扩散体积在物理上均须大于零，否则会出现除零；正确范围：> 0 的有限正数", nil)
		}
	}
	return nil
}

func (in M3PlateInput) Validate() error {
	if in.HasDs == 0 {
		return newError(ErrCodeMissingDs, "缺少固定相扩散系数 Ds（标记：缺参数、不可算）：液相传质阻力项 Cs 依赖 Ds，无通用关联式可推算，不可编造假数；正确范围：提供 > 0 m²/s 的 stationary_diffusivity_m2_s", nil)
	}
	for _, v := range []float64{
		in.ColumnLengthM, in.InnerDiameterM, in.FilmThicknessM, in.ParticleDiameterM,
		in.PackingLambda, in.TortuosityGammaM, in.MobileDiffusivityM2S,
		in.StationaryDiffusivityMS, in.CapacityFactor, in.LinearVelocityMS,
	} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "M3 传质模型输入包含 NaN/Inf：非有限几何或扩散参数会导致塔板高度计算失效；正确范围：所有参数均须为有限实数", nil)
		}
	}
	if in.ColumnLengthM <= 0 || in.FilmThicknessM <= 0 || in.MobileDiffusivityM2S <= 0 ||
		in.StationaryDiffusivityMS <= 0 || in.CapacityFactor < 0 || in.LinearVelocityMS <= 0 {
		return newError(ErrCodeOutOfRange, "M3 传质参数越界：柱长、液膜厚度 df、气相扩散 Dm、固定相扩散 Ds 与线速度均须为正，且 k' >= 0；正确范围：正有限数且 k' >= 0", nil)
	}
	switch in.ColumnGeometry {
	case M3ColumnCapillaryWCOT:
		if in.InnerDiameterM <= 0 {
			return newError(ErrCodeOutOfRange, "毛细管柱内径 inner_diameter_m 必须是正数：Golay 气相传质项 Cm 依赖 dc²，零或负值无物理意义；正确范围：> 0 m", nil)
		}
	case M3ColumnPacked:
		if in.ParticleDiameterM <= 0 || in.PackingLambda < 0 || in.TortuosityGammaM <= 0 {
			return newError(ErrCodeOutOfRange, "填充柱几何参数越界：粒径 dp 与曲折因子 gamma_m 须为正且填充因子 lambda >= 0；正确范围：dp > 0 m、gamma_m > 0、lambda >= 0", nil)
		}
	default:
		return newError(ErrCodeOutOfRange, "柱几何类型 column_geometry 无效：P4.4 仅支持毛细管柱（1）与填充柱（2），不含 PLOT 吸附层；正确范围：1 或 2", nil)
	}
	return nil
}

func (p M4EmgPeakInput) Validate() error {
	for _, v := range []float64{p.RetentionTimeS, p.SigmaS, p.TauS, p.PeakAreaSignalS} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "M4 EMG 峰参数包含 NaN/Inf：非有限数值无法计算指数修正高斯峰；正确范围：所有参数均须为有限实数", nil)
		}
	}
	if p.RetentionTimeS < 0 || p.SigmaS <= 0 || p.TauS < 0 || p.PeakAreaSignalS < 0 {
		return newError(ErrCodeOutOfRange, "M4 EMG 峰参数越界：高斯标准差 sigma_s 须为正，保留时间 tR、拖尾时间常数 tau_s 与峰面积均不能为负；正确范围：tR >= 0 s、sigma_s > 0 s、tau_s >= 0 s、area >= 0", nil)
	}
	return nil
}

func (c *Client) EstimateDmFuller(in M3FullerInput) (float64, error) {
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
	return c.loader.EstimateDmFuller(in)
}

func (c *Client) ComputeM3PlateHeight(in M3PlateInput) (M3PlateResult, error) {
	if err := in.Validate(); err != nil {
		return M3PlateResult{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return M3PlateResult{}, c.lastErr
		}
		return M3PlateResult{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	return c.loader.ComputeM3PlateHeight(in)
}

func (c *Client) ComputeM3Curve(baseIn M3PlateInput, velocitiesMS []float64) ([]float64, error) {
	if err := baseIn.Validate(); err != nil {
		return nil, err
	}
	if len(velocitiesMS) == 0 {
		return nil, newError(ErrCodeZeroLength, "线速度列表不能为空：至少需要 1 个线速度点才能计算 H(u) 曲线；正确范围：至少 1 个 > 0 m/s 的线速度", nil)
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return nil, c.lastErr
		}
		return nil, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	out := make([]float64, len(velocitiesMS))
	if err := c.loader.ComputeM3Curve(baseIn, velocitiesMS, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) AnalyzeM4Peak(peak M4EmgPeakInput) (M4PeakAnalysis, error) {
	if err := peak.Validate(); err != nil {
		return M4PeakAnalysis{}, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return M4PeakAnalysis{}, c.lastErr
		}
		return M4PeakAnalysis{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	return c.loader.AnalyzeM4Peak(peak)
}

func (c *Client) GenerateM4Chromatogram(cfg M1Config, peaks []M4EmgPeakInput) ([]float64, []float64, []M4PeakAnalysis, error) {
	if len(peaks) == 0 {
		return nil, nil, nil, newError(ErrCodeZeroLength, "峰列表不能为空：至少需要 1 个峰才能生成 EMG 色谱图；正确范围：至少 1 个峰", nil)
	}
	for _, p := range peaks {
		if err := p.Validate(); err != nil {
			return nil, nil, nil, err
		}
		sigmaEff := math.Sqrt(p.SigmaS*p.SigmaS + p.TauS*p.TauS)
		if cfg.SampleIntervalS > (sigmaEff/5.0)*(1.0+1e-12) {
			return nil, nil, nil, newError(ErrCodeCoarseSample, "采样间隔 sample_interval_s 对 EMG 有效峰宽过粗：要求 dt <= sigma_eff / 5 以保证拖尾峰形积分精度；正确范围：dt <= sigma_eff / 5", nil)
		}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return nil, nil, nil, c.lastErr
		}
		return nil, nil, nil, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	nPts, err := c.loader.M1RequiredPoints(cfg)
	if err != nil {
		return nil, nil, nil, err
	}
	timeS := make([]float64, nPts)
	signal := make([]float64, nPts)
	analyses := make([]M4PeakAnalysis, len(peaks))
	if err := c.loader.GenerateM4Chromatogram(cfg, peaks, timeS, signal, analyses); err != nil {
		return nil, nil, nil, err
	}
	return timeS, signal, analyses, nil
}
