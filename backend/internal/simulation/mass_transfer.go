package simulation

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
)

// MassTransferColumnParams specifies physical column geometry for M3 Golay / packed-bed plate height.
type MassTransferColumnParams struct {
	ColumnGeometry    string  `json:"column_geometry"` // "capillary" (WCOT) or "packed"
	ColumnLengthM     float64 `json:"column_length_m"`
	InnerDiameterM    float64 `json:"inner_diameter_m"`
	FilmThicknessM    float64 `json:"film_thickness_m"`
	ParticleDiameterM float64 `json:"particle_diameter_m,omitempty"`
	PackingLambda     float64 `json:"packing_lambda,omitempty"`
	TortuosityGammaM  float64 `json:"tortuosity_gamma_m,omitempty"`
	LinearVelocityMS  float64 `json:"linear_velocity_m_s"`
	FlowMode          int32   `json:"flow_mode"`
}

// MassTransferComponentParams specifies diffusion & EMG tailing parameters for one analyte.
type MassTransferComponentParams struct {
	ComponentParams
	MobileDiffusivityM2S    *float64 `json:"mobile_diffusivity_m2_s,omitempty"`
	CarrierDiffusionVolCm3  *float64 `json:"carrier_diffusion_vol_cm3,omitempty"`
	SoluteDiffusionVolCm3   *float64 `json:"solute_diffusion_vol_cm3,omitempty"`
	StationaryDiffusivityMS *float64 `json:"stationary_diffusivity_m2_s,omitempty"`
	EmgTauS                 float64  `json:"emg_tau_s"`
}

// MassTransferPreviewInput is the payload for POST /api/v1/simulation/mass-transfer-preview.
type MassTransferPreviewInput struct {
	Column           MassTransferColumnParams      `json:"column"`
	Carrier          CarrierParams                 `json:"carrier"`
	Components       []MassTransferComponentParams `json:"components"`
	Sampling         SamplingParams                `json:"sampling"`
	Detector         DetectorParams                `json:"detector"`
	InletPressurePa  *float64                      `json:"inlet_pressure_pa,omitempty"`
	OutletPressurePa *float64                      `json:"outlet_pressure_pa,omitempty"`
	VelocityGridMS   []float64                     `json:"velocity_grid_m_s,omitempty"`
}

// MassTransferComponentResult holds M3 plate height & M4 EMG shape metrics for one component.
type MassTransferComponentResult struct {
	Name                   string                      `json:"name"`
	MobileDiffusivityM2S   float64                     `json:"mobile_diffusivity_m2_s"`
	DmSource               string                      `json:"dm_source"`
	StationaryDiffusivity  float64                     `json:"stationary_diffusivity_m2_s"`
	M3Plate                engineclient.M3PlateResult  `json:"m3_plate"`
	PlateHeightCurveM      []float64                   `json:"plate_height_curve_m,omitempty"`
	GaussianRetentionTimeS float64                     `json:"gaussian_retention_time_s"`
	GaussianSigmaS         float64                     `json:"gaussian_sigma_s"`
	M4Analysis             engineclient.M4PeakAnalysis `json:"m4_analysis"`
	IntegratedArea         float64                     `json:"integrated_area"`
}

// MassTransferPreviewResult is returned by POST /api/v1/simulation/mass-transfer-preview.
type MassTransferPreviewResult struct {
	ModelID          string                        `json:"model_id"`
	ModelVersion     string                        `json:"model_version"`
	EngineVersion    string                        `json:"engine_version"`
	DetectorType     string                        `json:"detector_type"`
	ResponseUnit     string                        `json:"response_unit"`
	CompressibilityJ float64                       `json:"compressibility_j"`
	AvgPressurePa    float64                       `json:"avg_pressure_pa"`
	AvgVelocityMS    float64                       `json:"avg_velocity_m_s"`
	DeadTimeS        float64                       `json:"dead_time_s"`
	TimeS            []float64                     `json:"time_s"`
	Response         []float64                     `json:"response"`
	Components       []MassTransferComponentResult `json:"components"`
	Resolutions      []ResolutionPair              `json:"resolutions"`
	TotalArea        float64                       `json:"total_area"`
	Saturated        bool                          `json:"saturated"`
	SaturatedCount   uint64                        `json:"saturated_count"`
	ResultChecksum   string                        `json:"result_checksum"`
}

func (in MassTransferPreviewInput) Validate() error {
	geom := strings.ToLower(strings.TrimSpace(in.Column.ColumnGeometry))
	if geom == "" {
		geom = "capillary"
	}
	if geom != "capillary" && geom != "packed" {
		return fmt.Errorf("%w: 柱几何类型 column.column_geometry 无效：P4.4 仅支持毛细管柱（capillary）与填充柱（packed），不包含 PLOT 吸附层；正确范围：capillary 或 packed", ErrInvalidInput)
	}
	if err := checkFinitePos("柱长 column.column_length_m", in.Column.ColumnLengthM, "柱长是物理长度，零或负值无意义", "> 0 m 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("液膜厚度 column.film_thickness_m", in.Column.FilmThicknessM, "液相传质阻力项 Cs 依赖液膜厚度 df²，零或负值无物理意义", "> 0 m 的有限正数"); err != nil {
		return err
	}
	if geom == "capillary" {
		if err := checkFinitePos("毛细管内径 column.inner_diameter_m", in.Column.InnerDiameterM, "Golay 气相传质项 Cm 依赖 dc²，零或负值无物理意义", "> 0 m 的有限正数"); err != nil {
			return err
		}
	} else {
		if err := checkFinitePos("填充颗粒粒径 column.particle_diameter_m", in.Column.ParticleDiameterM, "填充柱涡流扩散与气相传质依赖粒径 dp，零或负值无物理意义", "> 0 m 的有限正数"); err != nil {
			return err
		}
		if err := checkFiniteNonNeg("填充结构因子 column.packing_lambda", in.Column.PackingLambda, "填充因子不能为负", ">= 0（默认 1.0）"); err != nil {
			return err
		}
		if in.Column.TortuosityGammaM != 0 {
			if err := checkFinitePos("曲折因子 column.tortuosity_gamma_m", in.Column.TortuosityGammaM, "曲折因子须为正", "> 0（默认 0.6）"); err != nil {
				return err
			}
		}
	}
	if err := checkFinitePos("载气线速度 column.linear_velocity_m_s", in.Column.LinearVelocityMS, "零或负线速度无法计算死时间与塔板高度", "> 0 m/s 的有限正数"); err != nil {
		return err
	}

	if in.OutletPressurePa != nil {
		if err := checkFinitePos("出口绝对压力 outlet_pressure_pa", *in.OutletPressurePa, "绝对压力不能为零或负", "> 0 Pa 的有限正数"); err != nil {
			return err
		}
	}
	if in.InletPressurePa != nil {
		po := 101325.0
		if in.OutletPressurePa != nil {
			po = *in.OutletPressurePa
		}
		if err := checkFiniteAny("入口绝对压力 inlet_pressure_pa", *in.InletPressurePa, "非有限压力无法计算压缩因子 j", ">= outlet_pressure_pa 的有限正数"); err != nil {
			return err
		}
		if *in.InletPressurePa < po {
			return fmt.Errorf("%w: 入口绝对压力 inlet_pressure_pa 不能小于出口压力 outlet_pressure_pa：载气需正向流动；正确范围：Pi >= Po", ErrInvalidInput)
		}
	}

	if len(in.Components) == 0 {
		return fmt.Errorf("%w: 组分列表 components 不能为空：至少需要 1 个组分才能执行传质仿真；正确范围：至少 1 个组分", ErrInvalidInput)
	}

	baseView := SimulationInput{
		Column: ColumnParams{
			ColumnLengthM:    in.Column.ColumnLengthM,
			InnerDiameterM:   math.Max(in.Column.InnerDiameterM, 1e-6),
			LinearVelocityMS: in.Column.LinearVelocityMS,
			VanDeemterAM:     0,
			VanDeemterBM2S:   1e-5,
			VanDeemterCS:     1e-4,
			FlowMode:         in.Column.FlowMode,
		},
		Carrier:    in.Carrier,
		Sampling:   in.Sampling,
		Detector:   in.Detector,
		Components: make([]ComponentParams, len(in.Components)),
	}
	for i, c := range in.Components {
		baseView.Components[i] = c.ComponentParams
	}
	if err := baseView.Validate(); err != nil {
		return err
	}

	for i, c := range in.Components {
		tag := fmt.Sprintf("组分 #%d (%s)", i+1, c.Name)
		if c.StationaryDiffusivityMS == nil {
			return fmt.Errorf("%w: %s 缺少固定相扩散系数 stationary_diffusivity_m2_s（标记：缺参数、不可算）：液相传质阻力项 Cs 依赖 Ds，无通用关联式可推算，不可编造假数；正确范围：提供 > 0 m²/s 的 stationary_diffusivity_m2_s", ErrInvalidInput, tag)
		}
		if err := checkFinitePos(tag+" 固定相扩散系数 stationary_diffusivity_m2_s", *c.StationaryDiffusivityMS, "固定相扩散系数须为正，零或负值会导致 Cs 除零或负塔板高度", "> 0 m²/s 的有限正数"); err != nil {
			return err
		}
		if c.MobileDiffusivityM2S != nil {
			if err := checkFinitePos(tag+" 气相扩散系数 mobile_diffusivity_m2_s", *c.MobileDiffusivityM2S, "气相扩散系数须为正，零或负值会导致 Cm/B 项除零", "> 0 m²/s 的有限正数"); err != nil {
				return err
			}
		} else {
			if c.CarrierDiffusionVolCm3 == nil || c.SoluteDiffusionVolCm3 == nil {
				return fmt.Errorf("%w: %s 未提供 mobile_diffusivity_m2_s 时必须提供 Fuller 扩散体积（carrier_diffusion_vol_cm3 与 solute_diffusion_vol_cm3）：否则无法通过 Fuller-Schettler-Giddings 关联式估算气相扩散系数 Dm；正确范围：直接提供 > 0 的 Dm 或提供 > 0 的载气与组分扩散体积", ErrInvalidInput, tag)
			}
			if err := checkFinitePos(tag+" 载气扩散体积 carrier_diffusion_vol_cm3", *c.CarrierDiffusionVolCm3, "Fuller 关联式要求扩散体积为正", "> 0 cm³/mol"); err != nil {
				return err
			}
			if err := checkFinitePos(tag+" 组分扩散体积 solute_diffusion_vol_cm3", *c.SoluteDiffusionVolCm3, "Fuller 关联式要求扩散体积为正", "> 0 cm³/mol"); err != nil {
				return err
			}
		}
		if err := checkFiniteNonNeg(tag+" 拖尾时间常数 emg_tau_s", c.EmgTauS, "EMG 指数衰减时间常数不能为负，负值会导致指数项发散", ">= 0 s（0 表示退化为理想高斯峰）"); err != nil {
			return err
		}
	}

	for i, u := range in.VelocityGridMS {
		if err := checkFinitePos(fmt.Sprintf("线速度网格点 velocity_grid_m_s[%d]", i), u, "线速度必须为正", "> 0 m/s"); err != nil {
			return err
		}
	}
	return nil
}

// MassTransferPreview executes the non-persisting M3 (Golay / packed-bed) + P4.1 + M4 (EMG) + M2 pipeline.
func (s *Service) MassTransferPreview(_ context.Context, in MassTransferPreviewInput) (MassTransferPreviewResult, error) {
	if err := in.Validate(); err != nil {
		return MassTransferPreviewResult{}, err
	}
	if s.engine == nil {
		return MassTransferPreviewResult{}, fmt.Errorf("simulation engine is not configured")
	}
	engVer, err := s.engine.Version()
	if err != nil {
		return MassTransferPreviewResult{}, err
	}

	po := 101325.0
	if in.OutletPressurePa != nil {
		po = *in.OutletPressurePa
	}
	pi := po
	if in.InletPressurePa != nil {
		pi = *in.InletPressurePa
	}

	P := pi / po
	dp := P - 1.0
	j := 1.0 - 0.5*dp
	if math.Abs(dp) >= 1e-12 {
		j = 3.0 * (P*P - 1.0) / (2.0 * (P*P*P - 1.0))
	}
	avgPressurePa := po / j
	uBar := in.Column.LinearVelocityMS * j
	tM := in.Column.ColumnLengthM / uBar

	geom := strings.ToLower(strings.TrimSpace(in.Column.ColumnGeometry))
	if geom == "" {
		geom = "capillary"
	}
	isPacked := geom == "packed"
	lambda := in.Column.PackingLambda
	if isPacked && lambda == 0 {
		lambda = 1.0
	}
	gammaM := 1.0
	if isPacked {
		gammaM = in.Column.TortuosityGammaM
		if gammaM == 0 {
			gammaM = 0.6
		}
	}

	numComp := len(in.Components)
	compResults := make([]MassTransferComponentResult, numComp)
	moleCurves := make([][]float64, numComp)
	var timeS []float64

	m1Cfg := engineclient.M1Config{
		StartTimeS:        in.Sampling.StartTimeS,
		EndTimeS:          in.Sampling.EndTimeS,
		SampleIntervalS:   in.Sampling.SampleIntervalS,
		BaselineSignal:    0.0,
		NoiseStddevSignal: 0.0,
		RandomSeed:        in.Sampling.RandomSeed,
	}

	for i, c := range in.Components {
		var dm float64
		var dmSource string
		if c.MobileDiffusivityM2S != nil {
			dm = *c.MobileDiffusivityM2S
			dmSource = "user_input"
		} else {
			dm = estimateDmFullerGo(
				in.Carrier.ColumnTemperatureK,
				avgPressurePa,
				in.Carrier.MolarMassKgMol,
				c.MolarMassKgMol,
				*c.CarrierDiffusionVolCm3,
				*c.SoluteDiffusionVolCm3,
			)
			dmSource = "fuller_schettler_giddings"
		}

		ds := *c.StationaryDiffusivityMS
		m3Res := computeM3PlateGo(
			isPacked,
			in.Column.ColumnLengthM,
			in.Column.InnerDiameterM,
			in.Column.FilmThicknessM,
			in.Column.ParticleDiameterM,
			lambda,
			gammaM,
			dm,
			ds,
			c.CapacityFactor,
			uBar,
		)

		var curve []float64
		if len(in.VelocityGridMS) > 0 {
			curve = make([]float64, len(in.VelocityGridMS))
			for idx, uPt := range in.VelocityGridMS {
				ptRes := computeM3PlateGo(
					isPacked,
					in.Column.ColumnLengthM,
					in.Column.InnerDiameterM,
					in.Column.FilmThicknessM,
					in.Column.ParticleDiameterM,
					lambda,
					gammaM,
					dm,
					ds,
					c.CapacityFactor,
					uPt,
				)
				curve[idx] = ptRes.PlateHeightM
			}
		}

		tRG := tM * (1.0 + c.CapacityFactor)
		sigmaG := tRG / math.Sqrt(m3Res.PlateNumber)
		sigmaEff := math.Sqrt(sigmaG*sigmaG + c.EmgTauS*c.EmgTauS)
		if in.Sampling.SampleIntervalS > (sigmaEff/5.0)*(1.0+1e-12) {
			return MassTransferPreviewResult{}, fmt.Errorf("%w: 采样间隔 sample_interval_s (%g s) 对组分 #%d (%s) 的有效峰宽过粗：要求 dt <= sigma_eff / 5（%.6g s）；正确范围：减小 sample_interval_s", ErrInvalidInput, in.Sampling.SampleIntervalS, i+1, c.Name, sigmaEff/5.0)
		}

		emgPeak := engineclient.M4EmgPeakInput{
			RetentionTimeS:  tRG,
			SigmaS:          sigmaG,
			TauS:            c.EmgTauS,
			PeakAreaSignalS: c.PeakAreaMoleFractionS,
		}
		analysis := analyzeM4PeakGo(emgPeak)
		tArr, yArr, err := generateM4SingleCurve(m1Cfg, emgPeak)
		if err != nil {
			return MassTransferPreviewResult{}, err
		}
		if i == 0 {
			timeS = tArr
		}
		moleCurves[i] = yArr

		compResults[i] = MassTransferComponentResult{
			Name:                   c.Name,
			MobileDiffusivityM2S:   dm,
			DmSource:               dmSource,
			StationaryDiffusivity:  ds,
			M3Plate:                m3Res,
			PlateHeightCurveM:      curve,
			GaussianRetentionTimeS: tRG,
			GaussianSigmaS:         sigmaG,
			M4Analysis:             analysis,
		}
	}

	resolutions := make([]ResolutionPair, 0)
	for i := 0; i+1 < numComp; i++ {
		wb1 := 4.0 * compResults[i].M4Analysis.EffectiveSigmaS
		wb2 := 4.0 * compResults[i+1].M4Analysis.EffectiveSigmaS
		rs, err := s.engine.ComputeM0Resolution(engineclient.M0ResolutionInput{
			RetentionTime1S: compResults[i].M4Analysis.MeanTimeM1S,
			PeakWidthBase1S: wb1,
			RetentionTime2S: compResults[i+1].M4Analysis.MeanTimeM1S,
			PeakWidthBase2S: wb2,
		})
		if err != nil {
			return MassTransferPreviewResult{}, err
		}
		resolutions = append(resolutions, ResolutionPair{
			Component1: in.Components[i].Name,
			Component2: in.Components[i+1].Name,
			Resolution: rs,
		})
	}

	detType := strings.ToUpper(strings.TrimSpace(in.Detector.Type))
	nPts := len(timeS)
	totalResp := make([]float64, nPts)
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
			_, err := s.engine.ApplyM2TCD(cfg, timeS, moleCurves[i], compResp)
			if err != nil {
				return MassTransferPreviewResult{}, err
			}
			area, err := s.engine.IntegrateTrapezoid(timeS, compResp)
			if err != nil {
				return MassTransferPreviewResult{}, err
			}
			compResults[i].IntegratedArea = area
			for jIdx := 0; jIdx < nPts; jIdx++ {
				totalResp[jIdx] += compResp[jIdx]
			}
		}
		t0 := timeS[0]
		for jIdx := 0; jIdx < nPts; jIdx++ {
			totalResp[jIdx] += in.Detector.BaselineOffsetMolMol + in.Detector.BaselineDriftMolMolPerS*(timeS[jIdx]-t0)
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
			return MassTransferPreviewResult{}, err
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
			_, err := s.engine.ApplyM2FID(cfg, timeS, massCurves[i], compResp)
			if err != nil {
				return MassTransferPreviewResult{}, err
			}
			area, err := s.engine.IntegrateTrapezoid(timeS, compResp)
			if err != nil {
				return MassTransferPreviewResult{}, err
			}
			compResults[i].IntegratedArea = area
			for jIdx := 0; jIdx < nPts; jIdx++ {
				totalResp[jIdx] += compResp[jIdx]
			}
		}
		t0 := timeS[0]
		for jIdx := 0; jIdx < nPts; jIdx++ {
			totalResp[jIdx] += in.Detector.BaselineOffsetKgS + in.Detector.BaselineDriftKgSPerS*(timeS[jIdx]-t0)
		}
	}

	var satCount uint64
	for jIdx := 0; jIdx < nPts; jIdx++ {
		if totalResp[jIdx] > satLimit {
			totalResp[jIdx] = satLimit
			satCount++
		} else if totalResp[jIdx] < -satLimit {
			totalResp[jIdx] = -satLimit
			satCount++
		}
	}

	totalArea, err := s.engine.IntegrateTrapezoid(timeS, totalResp)
	if err != nil {
		return MassTransferPreviewResult{}, err
	}

	return MassTransferPreviewResult{
		ModelID:          "M3-M4-M2",
		ModelVersion:     ModelVersionPipeline,
		EngineVersion:    engVer,
		DetectorType:     detType,
		ResponseUnit:     responseUnit,
		CompressibilityJ: j,
		AvgPressurePa:    avgPressurePa,
		AvgVelocityMS:    uBar,
		DeadTimeS:        tM,
		TimeS:            timeS,
		Response:         totalResp,
		Components:       compResults,
		Resolutions:      resolutions,
		TotalArea:        totalArea,
		Saturated:        satCount > 0,
		SaturatedCount:   satCount,
		ResultChecksum:   computeResultChecksum(timeS, totalResp),
	}, nil
}

func estimateDmFullerGo(tempK, pressurePa, carrierMMKgMol, soluteMMKgMol, vACm3, vBCm3 float64) float64 {
	mA := carrierMMKgMol * 1000.0
	mB := soluteMMKgMol * 1000.0
	pAtm := pressurePa / 101325.0
	vSum := math.Cbrt(vACm3) + math.Cbrt(vBCm3)
	return (1.00e-7 * math.Pow(tempK, 1.75) * math.Sqrt(1.0/mA+1.0/mB)) / (pAtm * vSum * vSum)
}

func computeM3PlateGo(isPacked bool, lengthM, dcM, dfM, dpM, lambda, gammaM, dm, ds, k, u float64) engineclient.M3PlateResult {
	onePlusKSq := (1.0 + k) * (1.0 + k)
	cs := ((2.0 * k) / (3.0 * onePlusKSq)) * ((dfM * dfM) / ds)
	var a, b, cm float64
	if !isPacked {
		a = 0.0
		b = 2.0 * dm
		// WCOT Golay inner-diameter dc form uses denominator 96 (radius r form uses 24).
		cm = ((1.0 + 6.0*k + 11.0*k*k) / (96.0 * onePlusKSq)) * ((dcM * dcM) / dm)
	} else {
		a = 2.0 * lambda * dpM
		b = 2.0 * gammaM * dm
		cm = ((0.01 * k * k) / onePlusKSq) * ((dpM * dpM) / dm)
	}
	c := cm + cs
	h := a + b/u + c*u
	return engineclient.M3PlateResult{
		EddyAM:            a,
		LongitudinalBM2S:  b,
		MobileCmS:         cm,
		StationaryCsS:     cs,
		TotalCS:           c,
		PlateHeightM:      h,
		PlateNumber:       lengthM / h,
		OptimalVelocityMS: math.Sqrt(b / c),
		MinPlateHeightM:   a + 2.0*math.Sqrt(b*c),
	}
}

func stableErfcxGo(z float64) float64 {
	if z < 26.0 {
		return math.Exp(z*z) * math.Erfc(z)
	}
	invZ := 1.0 / z
	invZ2 := invZ * invZ
	return (invZ / math.Sqrt(math.Pi)) * (1.0 - 0.5*invZ2 + 0.75*invZ2*invZ2)
}

func evalEmgPointGo(t float64, p engineclient.M4EmgPeakInput) float64 {
	if p.PeakAreaSignalS == 0 {
		return 0
	}
	u := (t - p.RetentionTimeS) / p.SigmaS
	if p.TauS <= 1e-12*p.SigmaS {
		h := p.PeakAreaSignalS / (p.SigmaS * math.Sqrt(2.0*math.Pi))
		return h * math.Exp(-0.5*u*u)
	}
	z := ((p.SigmaS / p.TauS) - u) / math.Sqrt2
	val := (p.PeakAreaSignalS / (2.0 * p.TauS)) * math.Exp(-0.5*u*u) * stableErfcxGo(z)
	if math.IsNaN(val) || math.IsInf(val, 0) || val < 0 {
		return 0
	}
	return val
}

func analyzeM4PeakGo(p engineclient.M4EmgPeakInput) engineclient.M4PeakAnalysis {
	varMu2 := p.SigmaS*p.SigmaS + p.TauS*p.TauS
	sigmaEff := math.Sqrt(varMu2)
	ratio := p.TauS / sigmaEff
	skew := 2.0 * ratio * ratio * ratio

	tApex := p.RetentionTimeS
	yApex := evalEmgPointGo(tApex, p)
	if p.TauS > 1e-12*p.SigmaS && p.PeakAreaSignalS > 0 {
		a := p.RetentionTimeS
		b := p.RetentionTimeS + math.Min(p.TauS, 4.0*p.SigmaS)
		invPhi := 0.6180339887498948482
		c := b - invPhi*(b-a)
		d := a + invPhi*(b-a)
		fc := evalEmgPointGo(c, p)
		fd := evalEmgPointGo(d, p)
		for iter := 0; iter < 80; iter++ {
			if fc > fd {
				b = d
				d = c
				fd = fc
				c = b - invPhi*(b-a)
				fc = evalEmgPointGo(c, p)
			} else {
				a = c
				c = d
				fc = fd
				d = a + invPhi*(b-a)
				fd = evalEmgPointGo(d, p)
			}
		}
		tApex = 0.5 * (a + b)
		yApex = evalEmgPointGo(tApex, p)
	}

	as10 := 1.0
	tf10 := 1.0
	if p.PeakAreaSignalS > 0 && yApex > 0 {
		target10 := 0.10 * yApex
		loL := p.RetentionTimeS - 10.0*sigmaEff
		hiL := tApex
		for iter := 0; iter < 80; iter++ {
			mid := 0.5 * (loL + hiL)
			if evalEmgPointGo(mid, p) < target10 {
				loL = mid
			} else {
				hiL = mid
			}
		}
		tLeft := 0.5 * (loL + hiL)

		loR := tApex
		hiR := tApex + 15.0*(p.SigmaS+p.TauS)
		for iter := 0; iter < 80; iter++ {
			mid := 0.5 * (loR + hiR)
			if evalEmgPointGo(mid, p) > target10 {
				loR = mid
			} else {
				hiR = mid
			}
		}
		tRight := 0.5 * (loR + hiR)

		a10 := tApex - tLeft
		b10 := tRight - tApex
		if a10 > 0 && b10 > 0 {
			as10 = b10 / a10
			tf10 = (a10 + b10) / (2.0 * a10)
		}
	}

	return engineclient.M4PeakAnalysis{
		AreaM0SignalS:     p.PeakAreaSignalS,
		MeanTimeM1S:       p.RetentionTimeS + p.TauS,
		VarianceMu2S2:     varMu2,
		EffectiveSigmaS:   sigmaEff,
		Skewness:          skew,
		ApexTimeS:         tApex,
		ApexHeightSignal:  yApex,
		AsymmetryFactorAs: as10,
		TailingFactorTf:   tf10,
	}
}

func generateM4SingleCurve(cfg engineclient.M1Config, p engineclient.M4EmgPeakInput) ([]float64, []float64, error) {
	span := cfg.EndTimeS - cfg.StartTimeS
	n := int(math.Floor(span/cfg.SampleIntervalS+1e-9)) + 1
	if n < 2 {
		return nil, nil, fmt.Errorf("%w: 采样点数不足 2 个", ErrInvalidInput)
	}
	tArr := make([]float64, n)
	yArr := make([]float64, n)
	for i := 0; i < n; i++ {
		tArr[i] = cfg.StartTimeS + float64(i)*cfg.SampleIntervalS
		yArr[i] = evalEmgPointGo(tArr[i], p)
	}
	return tArr, yArr, nil
}
