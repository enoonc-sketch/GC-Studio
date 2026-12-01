package simulation

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/columnlib"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
)

// TrajectoryPoint represents one sampled actual oven temperature, inlet pressure,
// and optional active detector temperature point (SI units).
type TrajectoryPoint struct {
	TimeS         float64 `json:"time_s"`
	TempK         float64 `json:"temp_k"`
	PressurePa    float64 `json:"pressure_pa"`
	DetectorTempK float64 `json:"detector_temp_k,omitempty"`
}

func validateTrajectory(traj []TrajectoryPoint, totalDurS float64, checkDetectorTemp bool) (float64, float64, error) {
	if len(traj) < 2 {
		return 0, 0, fmt.Errorf("%w: 实际轨迹 trajectory 不能为空且至少需要 2 个采样点：无法构建分段线性温度与压力插值曲线；正确范围：至少 2 个覆盖 [0, %.2f] s 的采样点", ErrInvalidInput, totalDurS)
	}
	minTempK := math.Inf(1)
	maxTempK := 0.0
	for i, pt := range traj {
		if math.IsNaN(pt.TimeS) || math.IsInf(pt.TimeS, 0) ||
			math.IsNaN(pt.TempK) || math.IsInf(pt.TempK, 0) ||
			math.IsNaN(pt.PressurePa) || math.IsInf(pt.PressurePa, 0) ||
			math.IsNaN(pt.DetectorTempK) || math.IsInf(pt.DetectorTempK, 0) {
			return 0, 0, fmt.Errorf("%w: 实际轨迹第 %d 点包含 NaN/Inf：非有限时间、温度或压力会导致插值与 RK4 积分失效；正确范围：所有数值须为有限实数", ErrInvalidInput, i+1)
		}
		if pt.TempK <= 0 {
			return 0, 0, fmt.Errorf("%w: 实际轨迹第 %d 点温度 temp_k (%.4f K) 必须为正数：绝对温度不能为零或负；正确范围：> 0 K", ErrInvalidInput, i+1, pt.TempK)
		}
		if pt.PressurePa <= 0 {
			return 0, 0, fmt.Errorf("%w: 实际轨迹第 %d 点压力 pressure_pa (%.2f Pa) 必须为正数：绝对压力不能为零或负；正确范围：> 0 Pa", ErrInvalidInput, i+1, pt.PressurePa)
		}
		if checkDetectorTemp && pt.DetectorTempK <= 0 {
			return 0, 0, fmt.Errorf("%w: 实际轨迹第 %d 点检测器温度 detector_temp_k (%.4f K) 必须为正数：启用检测器温度耦合时须提供正绝对温度；正确范围：> 0 K", ErrInvalidInput, i+1, pt.DetectorTempK)
		}
		if i > 0 && pt.TimeS <= traj[i-1].TimeS {
			return 0, 0, fmt.Errorf("%w: 实际轨迹时间未严格单调递增：第 %d 点 (%.6f s) 不大于前一点 (%.6f s)；正确范围：time_s 须严格递增", ErrInvalidInput, i+1, pt.TimeS, traj[i-1].TimeS)
		}
		if pt.TempK < minTempK {
			minTempK = pt.TempK
		}
		if pt.TempK > maxTempK {
			maxTempK = pt.TempK
		}
	}
	if traj[0].TimeS > 1e-12 || traj[len(traj)-1].TimeS < totalDurS-1e-12 {
		return 0, 0, fmt.Errorf("%w: 实际轨迹时间范围 [%.3f, %.3f] s 未覆盖程序总时长 [0, %.3f] s：缺少起止区间会导致外推失真；正确范围：起点 <= 0 s 且终点 >= %.3f s", ErrInvalidInput, traj[0].TimeS, traj[len(traj)-1].TimeS, totalDurS, totalDurS)
	}
	return minTempK, maxTempK, nil
}

// interpTrajectory linearly interpolates (TempK, PressurePa, DetectorTempK) at time t, clamping outside endpoints.
func interpTrajectory(traj []TrajectoryPoint, t float64) (float64, float64, float64) {
	if t <= traj[0].TimeS {
		return traj[0].TempK, traj[0].PressurePa, traj[0].DetectorTempK
	}
	last := len(traj) - 1
	if t >= traj[last].TimeS {
		return traj[last].TempK, traj[last].PressurePa, traj[last].DetectorTempK
	}
	idx := sort.Search(len(traj), func(i int) bool {
		return traj[i].TimeS >= t
	})
	if idx <= 0 {
		return traj[0].TempK, traj[0].PressurePa, traj[0].DetectorTempK
	}
	if traj[idx].TimeS == t {
		return traj[idx].TempK, traj[idx].PressurePa, traj[idx].DetectorTempK
	}
	p0 := traj[idx-1]
	p1 := traj[idx]
	frac := (t - p0.TimeS) / (p1.TimeS - p0.TimeS)
	tempK := p0.TempK + frac*(p1.TempK-p0.TempK)
	pressPa := p0.PressurePa + frac*(p1.PressurePa-p0.PressurePa)
	detK := p0.DetectorTempK + frac*(p1.DetectorTempK-p0.DetectorTempK)
	return tempK, pressPa, detK
}

// ProgrammedPreviewWithTrajectory runs temperature-programmed separation coupled to
// actual sampled oven temperature T_actual(t), inlet pressure Pi(t), optional axial gradient g,
// and optional TCD detector temperature T_det(t).
// Note: in.InletPressurePa is ignored in this coupled path because the instrument trajectory owns Pi(t).
func (s *Service) ProgrammedPreviewWithTrajectory(
	ctx context.Context,
	in ProgrammedPreviewInput,
	traj []TrajectoryPoint,
	colChecker ColumnConstraintChecker,
) (ProgrammedPreviewResult, error) {
	if err := in.Validate(); err != nil {
		return ProgrammedPreviewResult{}, err
	}

	segs, totalDur, err := in.TemperatureProg.buildSegments()
	if err != nil {
		return ProgrammedPreviewResult{}, err
	}

	useDetTemp := in.DetectorSetpointTempK != nil && *in.DetectorSetpointTempK > 0
	minActualTempK, maxActualTempK, err := validateTrajectory(traj, totalDur, useDetTemp)
	if err != nil {
		return ProgrammedPreviewResult{}, err
	}

	gradG := in.AxialGradientKPerM
	minFieldTempK := minActualTempK
	if gradG < 0 {
		minFieldTempK = minActualTempK + gradG*in.Column.ColumnLengthM
	}
	if minFieldTempK <= 0 {
		return ProgrammedPreviewResult{}, fmt.Errorf("%w: 柱轴向温度梯度 axial_gradient_k_per_m (%.4f K/m) 导致柱内最低温度 T(z,t) = %.4f K <= 0 K：绝对温度不能为零或负；正确范围：全程满足 T_oven(t) + g*z > 0 K", ErrInvalidInput, gradG, minFieldTempK)
	}

	maxTempK := in.TemperatureProg.InitialTempK
	for _, seg := range segs {
		endK := seg.t0K + seg.slopeKPs*(seg.tEnd-seg.tStart)
		if seg.t0K > maxTempK {
			maxTempK = seg.t0K
		}
		if endK > maxTempK {
			maxTempK = endK
		}
	}
	if maxActualTempK > maxTempK {
		maxTempK = maxActualTempK
	}
	if gradG > 0 {
		maxTempK += gradG * in.Column.ColumnLengthM
	}

	if colChecker != nil && strings.TrimSpace(in.ColumnID) != "" {
		filterRes, err := colChecker.FilterColumns(ctx, columnlib.FilterRequest{
			OperatingTempK: &maxTempK,
			CarrierGas:     in.Carrier.Name,
			DetectorType:   in.Detector.Type,
		})
		if err != nil {
			return ProgrammedPreviewResult{}, err
		}
		for _, rej := range filterRes.Rejected {
			if rej.Column.ID == strings.TrimSpace(in.ColumnID) {
				reasons := make([]string, 0, len(rej.Reasons))
				for _, r := range rej.Reasons {
					reasons = append(reasons, r.Message)
				}
				return ProgrammedPreviewResult{}, fmt.Errorf("%w: 所选色谱柱 %s 在程序升温最高温（含实际轨迹过冲与轴向梯度）%.2f K 下不满足硬约束（%s）；正确范围：将最高柱温控制在色谱柱额定耐温与兼容载气/检测器范围内", ErrInvalidInput, in.ColumnID, maxTempK, strings.Join(reasons, "；"))
			}
		}
	}

	engVer, err := s.engine.Version()
	if err != nil {
		return ProgrammedPreviewResult{}, err
	}

	po := 101325.0
	if in.OutletPressurePa != nil {
		po = *in.OutletPressurePa
	}
	for i, pt := range traj {
		if pt.PressurePa < po {
			return ProgrammedPreviewResult{}, fmt.Errorf("%w: 实际轨迹第 %d 点入口压力 (%.1f Pa) 小于出口压力 outlet_pressure_pa (%.1f Pa)：载气需正向流动，否则 James-Martin 修正不适用；正确范围：Pi(t) >= Po", ErrInvalidInput, i+1, pt.PressurePa, po)
		}
	}

	etaRef := 2.30e-5
	if in.RefViscosityPaS != nil {
		etaRef = *in.RefViscosityPaS
	}
	refTempK := in.TemperatureProg.InitialTempK
	if in.Carrier.ColumnTemperatureK > 0 {
		refTempK = in.Carrier.ColumnTemperatureK
	}

	baseStep := in.Sampling.SampleIntervalS
	if baseStep > 0.05 {
		baseStep = 0.05
	}

	numComp := len(in.Components)
	compOut := make([]ProgrammedComponentResult, numComp)
	elutionDetTempK := make([]float64, numComp)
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
		vth := c.VanTHoff
		tr, err := integrateCoupledRetention(
			in.Column.ColumnLengthM,
			in.Column.InnerDiameterM,
			po,
			refTempK,
			etaRef,
			in.Column.LinearVelocityMS,
			vth.RefTempK,
			vth.RefKPrime,
			vth.DeltaHJPerMol,
			gradG,
			traj,
			totalDur,
			baseStep,
		)
		if err != nil {
			return ProgrammedPreviewResult{}, err
		}

		tOvenElute, piElute, tDetElute := interpTrajectory(traj, tr)
		tElute := tOvenElute + gradG*in.Column.ColumnLengthM
		elutionDetTempK[i] = tDetElute

		kpElute := evalVanTHoffGo(vth.RefTempK, vth.RefKPrime, vth.DeltaHJPerMol, tElute)
		etaElute := etaRef * math.Pow(tElute/refTempK, 0.7)
		uBarElute := evalAvgVelocityAtTemp(
			in.Column.ColumnLengthM,
			in.Column.InnerDiameterM,
			piElute,
			po,
			refTempK,
			etaRef,
			etaElute,
			in.Column.LinearVelocityMS,
		)

		bT := in.Column.VanDeemterBM2S * math.Pow(tElute/refTempK, 1.75)
		cT := in.Column.VanDeemterCS * (etaElute / etaRef)
		plateH := (bT / uBarElute) + (cT * uBarElute)
		plateN := in.Column.ColumnLengthM / plateH
		sigma := tr / math.Sqrt(plateN)
		wb := 4.0 * sigma
		wh := 2.355 * sigma
		peakH := c.PeakAreaMoleFractionS / (sigma * math.Sqrt(2.0*math.Pi))

		chrom, err := s.engine.GenerateM1Chromatogram(m1Cfg, []engineclient.M1PeakInput{
			{
				RetentionTimeS:  tr,
				SigmaS:          sigma,
				PeakAreaSignalS: c.PeakAreaMoleFractionS,
				SpecMode:        engineclient.PeakSpecArea,
			},
		})
		if err != nil {
			return ProgrammedPreviewResult{}, err
		}
		if i == 0 {
			timeS = chrom.TimeS
		}
		moleCurves[i] = chrom.Signal
		compOut[i] = ProgrammedComponentResult{
			Name:             c.Name,
			RetentionTimeS:   tr,
			ElutionTempK:     tElute,
			KPrimeAtElution:  kpElute,
			SigmaS:           sigma,
			PeakWidthBaseS:   wb,
			PeakWidthHalfS:   wh,
			PeakHeightSignal: peakH,
		}
	}

	resolutions := make([]ResolutionPair, 0)
	for i := 0; i+1 < numComp; i++ {
		rs, err := s.engine.ComputeM0Resolution(engineclient.M0ResolutionInput{
			RetentionTime1S: compOut[i].RetentionTimeS,
			PeakWidthBase1S: compOut[i].PeakWidthBaseS,
			RetentionTime2S: compOut[i+1].RetentionTimeS,
			PeakWidthBase2S: compOut[i+1].PeakWidthBaseS,
		})
		if err != nil {
			return ProgrammedPreviewResult{}, err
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
			// TCD thermal conductivity scaling at elution detector temperature:
			// lambda(T_det) = lambda_setpoint * (T_det / T_setpoint)^0.7
			lambdaScale := 1.0
			if useDetTemp && elutionDetTempK[i] > 0 {
				lambdaScale = math.Pow(elutionDetTempK[i]/(*in.DetectorSetpointTempK), 0.7)
			}
			cfg := engineclient.M2TcdConfig{
				CarrierThermalCondWMK:   in.Carrier.ThermalCondWMK * lambdaScale,
				ComponentThermalCondWMK: comp.ThermalCondWMK * lambdaScale,
				TcdSensitivityPerWMK:    in.Detector.TcdSensitivityPerWMK,
				TimeConstantTauS:        in.Detector.TimeConstantTauS,
				BaselineOffsetMolMol:    0.0,
				BaselineDriftMolMolPerS: 0.0,
				SaturationLimitMolMol:   math.MaxFloat64 / 4.0,
			}
			_, err := s.engine.ApplyM2TCD(cfg, timeS, moleCurves[i], compResp)
			if err != nil {
				return ProgrammedPreviewResult{}, err
			}
			area, err := s.engine.IntegrateTrapezoid(timeS, compResp)
			if err != nil {
				return ProgrammedPreviewResult{}, err
			}
			compOut[i].IntegratedArea = area
			for j := 0; j < nPts; j++ {
				totalResp[j] += compResp[j]
			}
		}
		t0 := timeS[0]
		for j := 0; j < nPts; j++ {
			totalResp[j] += in.Detector.BaselineOffsetMolMol + in.Detector.BaselineDriftMolMolPerS*(timeS[j]-t0)
		}
	} else {
		// FID response is proportional to carbon mass flow and not scaled by detector temperature.
		responseUnit = "kg/s"
		satLimit = in.Detector.SaturationLimitKgS
		molarMasses := make([]float64, numComp)
		for i, comp := range in.Components {
			molarMasses[i] = comp.MolarMassKgMol
		}
		massCurves, err := ConvertMoleFractionsToMassFractions(in.Carrier.MolarMassKgMol, molarMasses, moleCurves)
		if err != nil {
			return ProgrammedPreviewResult{}, err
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
				return ProgrammedPreviewResult{}, err
			}
			area, err := s.engine.IntegrateTrapezoid(timeS, compResp)
			if err != nil {
				return ProgrammedPreviewResult{}, err
			}
			compOut[i].IntegratedArea = area
			for j := 0; j < nPts; j++ {
				totalResp[j] += compResp[j]
			}
		}
		t0 := timeS[0]
		for j := 0; j < nPts; j++ {
			totalResp[j] += in.Detector.BaselineOffsetKgS + in.Detector.BaselineDriftKgSPerS*(timeS[j]-t0)
		}
	}

	var satCount uint64
	for j := 0; j < nPts; j++ {
		if totalResp[j] > satLimit {
			totalResp[j] = satLimit
			satCount++
		} else if totalResp[j] < -satLimit {
			totalResp[j] = -satLimit
			satCount++
		}
	}

	totalArea, err := s.engine.IntegrateTrapezoid(timeS, totalResp)
	if err != nil {
		return ProgrammedPreviewResult{}, err
	}

	return ProgrammedPreviewResult{
		ModelID:               ModelIDPipeline + "+TP",
		ModelVersion:          ModelVersionPipeline,
		EngineVersion:         engVer,
		DetectorType:          detType,
		ResponseUnit:          responseUnit,
		TotalProgramDurationS: totalDur,
		MaxProgramTempK:       maxTempK,
		TimeS:                 timeS,
		Response:              totalResp,
		Components:            compOut,
		Resolutions:           resolutions,
		TotalArea:             totalArea,
		Saturated:             satCount > 0,
		SaturatedCount:        satCount,
		ResultChecksum:        computeResultChecksum(timeS, totalResp),
	}, nil
}

func integrateCoupledRetention(
	lengthM, dcM, po, refTempK, etaRef, refUBar, vthRefK, vthKRef, vthDeltaH, gradG float64,
	traj []TrajectoryPoint,
	totalDur float64,
	initialStepS float64,
) (float64, error) {
	runRK4 := func(stepS float64) (float64, bool) {
		rhs := func(t, z float64) float64 {
			tOven, pi, _ := interpTrajectory(traj, t)
			tempK := tOven + gradG*z
			etaT := etaRef * math.Pow(tempK/refTempK, 0.7)
			uBar := evalAvgVelocityAtTemp(lengthM, dcM, pi, po, refTempK, etaRef, etaT, refUBar)
			kp := evalVanTHoffGo(vthRefK, vthKRef, vthDeltaH, tempK)
			return uBar / (1.0 + kp)
		}
		t := 0.0
		z := 0.0
		for t < totalDur && z < lengthM {
			h := stepS
			if t+h > totalDur {
				h = totalDur - t
			}
			k1 := rhs(t, z)
			k2 := rhs(t+0.5*h, z+0.5*h*k1)
			k3 := rhs(t+0.5*h, z+0.5*h*k2)
			k4 := rhs(t+h, z+h*k3)
			dz := (h / 6.0) * (k1 + 2*k2 + 2*k3 + k4)
			if z+dz >= lengthM {
				frac := 0.0
				if dz > 0 {
					frac = (lengthM - z) / dz
				}
				return t + frac*h, true
			}
			z += dz
			t += h
		}
		return 0, false
	}

	dt := initialStepS
	tr, ok := runRK4(dt)
	if !ok {
		return 0, fmt.Errorf("%w: 组分在程序总时长 (%.2f s) 内未流出色谱柱：请延长末温保留时间、提高升温速率或降低柱温/k'", ErrInvalidInput, totalDur)
	}

	converged := false
	lastRelDiff := math.Inf(1)
	for iter := 0; iter < 8; iter++ {
		half := dt * 0.5
		trHalf, okHalf := runRK4(half)
		if !okHalf {
			return 0, fmt.Errorf("%w: 积分步长细化至 %.6g s 时未能命中流出区间：数值积分未收敛；请减小初始步长或检查温度程序", ErrInvalidInput, half)
		}
		relDiff := math.Abs(trHalf-tr) / math.Abs(trHalf)
		lastRelDiff = relDiff
		dt = half
		tr = trHalf
		if relDiff < 1e-9 {
			converged = true
			break
		}
	}
	if !converged {
		return 0, fmt.Errorf("%w: 步长减半迭代未达到 1e-9 收敛容差（当前相对差 %.3e）：请减小初始步长后再试", ErrInvalidInput, lastRelDiff)
	}
	return tr, nil
}
