package simulation

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/columnlib"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
)

const (
	MaxProgramRamps    = engineclient.TpMaxRamps
	MaxProgramDuration = engineclient.TpMaxDurationS
)

// VanTHoffInput defines van 't Hoff retention parameters for a component in programmed temperature:
//
//	ln k'(T) = ln(k_ref_prime) - (delta_h_j_per_mol / R) * (1/T - 1/ref_temp_k)
//
// If omitted or HasParams == false, the component is marked missing thermodynamic parameters
// for programmed-temperature calculation rather than fabricated.
type VanTHoffInput struct {
	HasParams     bool    `json:"has_params"`
	RefTempK      float64 `json:"ref_temp_k"`
	RefKPrime     float64 `json:"ref_k_prime"`
	DeltaHJPerMol float64 `json:"delta_h_j_per_mol"`
}

// RampSegmentInput defines a non-negative heating segment (K/min to target_temp_k).
type RampSegmentInput struct {
	RampRateKPerMin float64 `json:"ramp_rate_k_per_min"`
	TargetTempK     float64 `json:"target_temp_k"`
}

// TemperatureProgramInput specifies initial hold, heating ramps (<= 8), and final hold.
// Total duration is derived from the program segments. No cooling segments are supported.
type TemperatureProgramInput struct {
	InitialTempK float64            `json:"initial_temp_k"`
	InitialHoldS float64            `json:"initial_hold_s"`
	Ramps        []RampSegmentInput `json:"ramps"`
	FinalHoldS   float64            `json:"final_hold_s"`
}

// ProgrammedComponentInput extends ComponentParams with optional van 't Hoff parameters.
type ProgrammedComponentInput struct {
	ComponentParams
	VanTHoff *VanTHoffInput `json:"van_t_hoff,omitempty"`
}

// ProgrammedPreviewInput is the request payload for POST /api/v1/simulation/programmed-preview.
type ProgrammedPreviewInput struct {
	Column                ColumnParams               `json:"column"`
	Carrier               CarrierParams              `json:"carrier"`
	Components            []ProgrammedComponentInput `json:"components"`
	Sampling              SamplingParams             `json:"sampling"`
	Detector              DetectorParams             `json:"detector"`
	ColumnID              string                     `json:"column_id,omitempty"`
	InletPressurePa       *float64                   `json:"inlet_pressure_pa,omitempty"`
	OutletPressurePa      *float64                   `json:"outlet_pressure_pa,omitempty"`
	RefViscosityPaS       *float64                   `json:"ref_viscosity_pa_s,omitempty"`
	AxialGradientKPerM    float64                    `json:"axial_gradient_k_per_m,omitempty"`
	DetectorSetpointTempK *float64                   `json:"detector_setpoint_temp_k,omitempty"`
	TemperatureProg       TemperatureProgramInput    `json:"temperature_program"`
}

// ProgrammedComponentResult holds per-component programmed retention and peak width metrics.
type ProgrammedComponentResult struct {
	Name             string  `json:"name"`
	RetentionTimeS   float64 `json:"retention_time_s"`
	ElutionTempK     float64 `json:"elution_temp_k"`
	KPrimeAtElution  float64 `json:"k_prime_at_elution"`
	SigmaS           float64 `json:"sigma_s"`
	PeakWidthBaseS   float64 `json:"peak_width_base_s"`
	PeakWidthHalfS   float64 `json:"peak_width_half_s"`
	PeakHeightSignal float64 `json:"peak_height_signal"`
	IntegratedArea   float64 `json:"integrated_area"`
}

// ProgrammedPreviewResult is returned by POST /api/v1/simulation/programmed-preview.
type ProgrammedPreviewResult struct {
	ModelID               string                      `json:"model_id"`
	ModelVersion          string                      `json:"model_version"`
	EngineVersion         string                      `json:"engine_version"`
	DetectorType          string                      `json:"detector_type"`
	ResponseUnit          string                      `json:"response_unit"`
	TotalProgramDurationS float64                     `json:"total_program_duration_s"`
	MaxProgramTempK       float64                     `json:"max_program_temp_k"`
	TimeS                 []float64                   `json:"time_s"`
	Response              []float64                   `json:"response"`
	Components            []ProgrammedComponentResult `json:"components"`
	Resolutions           []ResolutionPair            `json:"resolutions"`
	TotalArea             float64                     `json:"total_area"`
	Saturated             bool                        `json:"saturated"`
	SaturatedCount        uint64                      `json:"saturated_count"`
	ResultChecksum        string                      `json:"result_checksum"`
}

// ColumnConstraintChecker abstracts B2.2 column hard-constraint evaluation for temperature programs.
type ColumnConstraintChecker interface {
	FilterColumns(ctx context.Context, req columnlib.FilterRequest) (columnlib.FilterResult, error)
}

type tempSeg struct {
	tStart   float64
	tEnd     float64
	t0K      float64
	slopeKPs float64
}

// ComputeTotalDuration calculates total duration [s] of a valid temperature program.
func (p TemperatureProgramInput) ComputeTotalDuration() (float64, error) {
	if err := p.Validate(); err != nil {
		return 0, err
	}
	_, dur, err := p.buildSegments()
	return dur, err
}

// TemperatureAt returns piecewise-linear column temperature T(t) [K] at time_s [s].
func (p TemperatureProgramInput) TemperatureAt(timeS float64) (float64, error) {
	if math.IsNaN(timeS) || math.IsInf(timeS, 0) {
		return 0, fmt.Errorf("%w: 查询时刻 time_s 必须为有限数值：NaN 或 Inf 无法查询对应柱温；正确范围：有限实数（单位：s）", ErrInvalidInput)
	}
	segs, _, err := p.buildSegments()
	if err != nil {
		return 0, err
	}
	return evalTempSegs(segs, p.InitialTempK, timeS), nil
}

// Validate checks temperature program syntax, heating-only rules, ramp count <= 8, and duration <= 14400 s.
func (p TemperatureProgramInput) Validate() error {
	if err := checkFinitePos(
		"程序初始温度 temperature_program.initial_temp_k",
		p.InitialTempK,
		"开尔文零度是绝对零度，零或负热力学温度不存在",
		"> 0 K 的有限正数",
	); err != nil {
		return err
	}
	if err := checkFiniteNonNeg(
		"初始恒温保留 initial_hold_s",
		p.InitialHoldS,
		"恒温保留时长为时间跨度，负值没有物理意义",
		">= 0 s 的有限实数",
	); err != nil {
		return err
	}
	if err := checkFiniteNonNeg(
		"终温恒温保留 final_hold_s",
		p.FinalHoldS,
		"终温保留时长为时间跨度，负值没有物理意义",
		">= 0 s 的有限实数",
	); err != nil {
		return err
	}
	if len(p.Ramps) > MaxProgramRamps {
		return fmt.Errorf("%w: 升温段数量 ramps 超过上限：单条温度程序最多支持 %d 个升温段；正确范围：0 到 %d 个升温段", ErrInvalidInput, MaxProgramRamps, MaxProgramRamps)
	}

	curT := p.InitialTempK
	totalDur := p.InitialHoldS + p.FinalHoldS
	for i, r := range p.Ramps {
		if math.IsNaN(r.RampRateKPerMin) || math.IsInf(r.RampRateKPerMin, 0) {
			return fmt.Errorf("%w: 第 %d 段升温速率 ramp_rate_k_per_min 必须为有限数值：NaN 或 Inf 无法计算升温斜率；正确范围：>= 0 K/min 的有限实数", ErrInvalidInput, i+1)
		}
		if r.RampRateKPerMin < 0 {
			return fmt.Errorf("%w: 第 %d 段升温速率 ramp_rate_k_per_min 不能为负：P4.3 仅支持升温（速率 >= 0）与保留，不支持降温段；正确范围：>= 0 K/min", ErrInvalidInput, i+1)
		}
		if math.IsNaN(r.TargetTempK) || math.IsInf(r.TargetTempK, 0) || r.TargetTempK <= 0 {
			return fmt.Errorf("%w: 第 %d 段目标温度 target_temp_k 必须为有限正数：开尔文温度须高于绝对零度（0 K）；正确范围：>= 当前温度且 > 0 K", ErrInvalidInput, i+1)
		}
		if r.TargetTempK < curT {
			return fmt.Errorf("%w: 第 %d 段目标温度 (%.2f K) 低于当前温度 (%.2f K)：P4.3 仅支持升温段，目标温度不得低于当前温度；正确范围：target_temp_k >= %.2f K", ErrInvalidInput, i+1, r.TargetTempK, curT, curT)
		}
		dT := r.TargetTempK - curT
		if dT > 0 {
			if r.RampRateKPerMin == 0 {
				return fmt.Errorf("%w: 第 %d 段升温速率为 0 但目标温度高于当前温度：零速率无法在有限时间内达到更高温度；正确范围：ramp_rate_k_per_min > 0 K/min", ErrInvalidInput, i+1)
			}
			totalDur += dT / (r.RampRateKPerMin / 60.0)
		}
		curT = r.TargetTempK
	}

	if math.IsNaN(totalDur) || math.IsInf(totalDur, 0) || totalDur <= 0 || totalDur > MaxProgramDuration {
		return fmt.Errorf("%w: 温度程序总时长 (%.2f s) 超出允许上限：总时长须为正且不超过 %.0f s（4 小时），以避免过长积分耗时与内存开销；正确范围：0 < 总时长 <= %.0f s", ErrInvalidInput, totalDur, MaxProgramDuration, MaxProgramDuration)
	}
	return nil
}

func (p TemperatureProgramInput) buildSegments() ([]tempSeg, float64, error) {
	if err := p.Validate(); err != nil {
		return nil, 0, err
	}
	var segs []tempSeg
	tCur := 0.0
	tTemp := p.InitialTempK

	if p.InitialHoldS > 0 {
		segs = append(segs, tempSeg{tStart: tCur, tEnd: tCur + p.InitialHoldS, t0K: tTemp, slopeKPs: 0})
		tCur += p.InitialHoldS
	}
	for _, r := range p.Ramps {
		dT := r.TargetTempK - tTemp
		if dT > 0 {
			slope := r.RampRateKPerMin / 60.0
			dt := dT / slope
			segs = append(segs, tempSeg{tStart: tCur, tEnd: tCur + dt, t0K: tTemp, slopeKPs: slope})
			tCur += dt
			tTemp = r.TargetTempK
		}
	}
	if p.FinalHoldS > 0 {
		segs = append(segs, tempSeg{tStart: tCur, tEnd: tCur + p.FinalHoldS, t0K: tTemp, slopeKPs: 0})
		tCur += p.FinalHoldS
	}
	return segs, tCur, nil
}

func evalTempSegs(segs []tempSeg, initialK, t float64) float64 {
	if len(segs) == 0 {
		return initialK
	}
	if t <= segs[0].tStart {
		return segs[0].t0K
	}
	for _, s := range segs {
		if t <= s.tEnd {
			return s.t0K + s.slopeKPs*(t-s.tStart)
		}
	}
	last := segs[len(segs)-1]
	return last.t0K + last.slopeKPs*(last.tEnd-last.tStart)
}

// Validate checks programmed-preview inputs including van 't Hoff parameter availability.
func (in ProgrammedPreviewInput) Validate() error {
	if err := in.TemperatureProg.Validate(); err != nil {
		return err
	}

	isoView := SimulationInput{
		Column:     in.Column,
		Carrier:    in.Carrier,
		Sampling:   in.Sampling,
		Detector:   in.Detector,
		Components: make([]ComponentParams, len(in.Components)),
	}
	isoView.Carrier.TemperatureMode = TempModeIsothermal
	isoView.Carrier.ColumnTemperatureK = in.TemperatureProg.InitialTempK
	for i, c := range in.Components {
		cp := c.ComponentParams
		if c.VanTHoff != nil && c.VanTHoff.HasParams {
			cp.CapacityFactor = c.VanTHoff.RefKPrime
		}
		isoView.Components[i] = cp
	}
	if err := isoView.Validate(); err != nil {
		return err
	}

	if in.InletPressurePa != nil {
		if err := checkFiniteAny("入口绝对压力 inlet_pressure_pa", *in.InletPressurePa, "非有限压力无法计算压缩因子 j", "有限正数且 >= outlet_pressure_pa（单位：Pa）"); err != nil {
			return err
		}
	}
	if in.OutletPressurePa != nil {
		if err := checkFinitePos("出口绝对压力 outlet_pressure_pa", *in.OutletPressurePa, "绝对压力不能为零或负", "> 0 Pa 的有限正数"); err != nil {
			return err
		}
	}
	if in.RefViscosityPaS != nil {
		if err := checkFinitePos("参考载气黏度 ref_viscosity_pa_s", *in.RefViscosityPaS, "黏度须为正才能按温度幂律缩放", "> 0 Pa·s 的有限正数"); err != nil {
			return err
		}
	}
	if err := checkFiniteAny("柱轴向温度梯度 axial_gradient_k_per_m", in.AxialGradientKPerM, "非有限梯度无法计算柱内温度场 T(z,t)", "有限实数（单位：K/m，默认 0）"); err != nil {
		return err
	}
	if in.DetectorSetpointTempK != nil {
		if err := checkFinitePos("检测器设定温度 detector_setpoint_temp_k", *in.DetectorSetpointTempK, "绝对温度不能为零或负", "> 0 K 的有限正数"); err != nil {
			return err
		}
	}

	for i, c := range in.Components {
		if c.VanTHoff == nil || !c.VanTHoff.HasParams {
			return fmt.Errorf("%w: 组分 #%d (%s) 缺少 van 't Hoff 热力学参数（标记：缺参数、不可算）：程序升温需要 van 't Hoff 参数计算随温度变化的 k'(T)，库组分暂无热力学数据时不可编造假数；正确范围：补充 has_params=true 的 ref_temp_k > 0、ref_k_prime >= 0 与 delta_h_j_per_mol", ErrInvalidInput, i+1, c.Name)
		}
		if err := checkFinitePos(fmt.Sprintf("组分 #%d (%s) 参考温度 ref_temp_k", i+1, c.Name), c.VanTHoff.RefTempK, "参考温度须高于绝对零度", "> 0 K 的有限正数"); err != nil {
			return err
		}
		if err := checkFiniteNonNeg(fmt.Sprintf("组分 #%d (%s) 参考容量因子 ref_k_prime", i+1, c.Name), c.VanTHoff.RefKPrime, "容量因子分配比不能为负", ">= 0 的有限实数"); err != nil {
			return err
		}
		if err := checkFiniteAny(fmt.Sprintf("组分 #%d (%s) 焓变 delta_h_j_per_mol", i+1, c.Name), c.VanTHoff.DeltaHJPerMol, "非有限焓变会导致 ln k'(T) 溢出", "有限实数（单位：J/mol）"); err != nil {
			return err
		}
	}
	return nil
}

// ProgrammedPreview runs a non-persisting temperature-programmed simulation using Go RK4 integration
// (integrateProgrammedRetention) rather than calling gc_tp_simulate_peak.
func (s *Service) ProgrammedPreview(
	ctx context.Context,
	in ProgrammedPreviewInput,
	colChecker ColumnConstraintChecker,
) (ProgrammedPreviewResult, error) {
	if err := in.Validate(); err != nil {
		return ProgrammedPreviewResult{}, err
	}

	segs, totalDur, err := in.TemperatureProg.buildSegments()
	if err != nil {
		return ProgrammedPreviewResult{}, err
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
				return ProgrammedPreviewResult{}, fmt.Errorf("%w: 所选色谱柱 %s 在程序升温最高温 %.2f K 下不满足硬约束（%s）；正确范围：将最高柱温控制在色谱柱额定耐温与兼容载气/检测器范围内", ErrInvalidInput, in.ColumnID, maxTempK, strings.Join(reasons, "；"))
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
	pi := po
	if in.InletPressurePa != nil {
		pi = *in.InletPressurePa
	}
	if pi < po {
		return ProgrammedPreviewResult{}, fmt.Errorf("%w: 入口绝对压力 inlet_pressure_pa (%.1f Pa) 不能小于出口压力 outlet_pressure_pa (%.1f Pa)：载气需正向流动，否则 James-Martin 修正不适用；正确范围：Pi >= Po", ErrInvalidInput, pi, po)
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
		tr, err := integrateProgrammedRetention(
			in.Column.ColumnLengthM,
			in.Column.InnerDiameterM,
			pi,
			po,
			refTempK,
			etaRef,
			in.Column.LinearVelocityMS,
			vth.RefTempK,
			vth.RefKPrime,
			vth.DeltaHJPerMol,
			segs,
			totalDur,
			baseStep,
		)
		if err != nil {
			return ProgrammedPreviewResult{}, err
		}

		tElute := evalTempSegs(segs, in.TemperatureProg.InitialTempK, tr)
		kpElute := evalVanTHoffGo(vth.RefTempK, vth.RefKPrime, vth.DeltaHJPerMol, tElute)
		etaElute := etaRef * math.Pow(tElute/refTempK, 0.7)
		uBarElute := evalAvgVelocityAtTemp(
			in.Column.ColumnLengthM,
			in.Column.InnerDiameterM,
			pi,
			po,
			refTempK,
			etaRef,
			etaElute,
			in.Column.LinearVelocityMS,
		)

		// Golay A = 0: B(T) = B_ref * (T / T_ref)^1.75, C(T) = C_ref * (eta(T) / eta_ref).
		// Peak compression under temperature programming is not modeled in P4.3 (sigma = tR / sqrt(N)).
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

func evalVanTHoffGo(refTempK, refKPrime, deltaH, tempK float64) float64 {
	if refKPrime == 0 {
		return 0
	}
	return refKPrime * math.Exp(-(deltaH/engineclient.TpGasConstantR)*((1.0/tempK)-(1.0/refTempK)))
}

// evalAvgVelocityAtTemp matches engine/src/tp.cpp:
// - When Pi > Po > 0: u0(T) = dc^2*(Pi^2 - Po^2)/(64*eta(T)*L*Po), u_bar(T) = j * u0(T).
// - When Pi == Po (P = 1 -> j = 1): viscosity-scaled velocity u_bar(T) = refUBar * (etaRef / etaT).
func evalAvgVelocityAtTemp(lengthM, dcM, pi, po, refTempK, etaRef, etaT, refUBar float64) float64 {
	_ = refTempK
	if pi > po && po > 0 {
		P := pi / po
		dp := P - 1.0
		j := 1.0 - 0.5*dp
		if math.Abs(dp) >= 1e-12 {
			j = 3.0 * (P*P - 1.0) / (2.0 * (P*P*P - 1.0))
		}
		u0 := (dcM * dcM * (pi*pi - po*po)) / (64.0 * etaT * lengthM * po)
		return j * u0
	}
	return refUBar * (etaRef / etaT)
}

func integrateProgrammedRetention(
	lengthM, dcM, pi, po, refTempK, etaRef, refUBar, vthRefK, vthKRef, vthDeltaH float64,
	segs []tempSeg,
	totalDur float64,
	initialStepS float64,
) (float64, error) {
	runRK4 := func(stepS float64) (float64, bool) {
		rhs := func(t float64) float64 {
			tempK := evalTempSegs(segs, segs[0].t0K, t)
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
			k1 := rhs(t)
			k2 := rhs(t + 0.5*h)
			k3 := rhs(t + 0.5*h)
			k4 := rhs(t + h)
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
