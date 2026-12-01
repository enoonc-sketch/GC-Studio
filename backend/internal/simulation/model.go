package simulation

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
)

const (
	ModelIDPipeline      = "M0-M1-M2"
	ModelVersionPipeline = "1.0.0"

	StatusPending = "pending"
	StatusRunning = "running"
	StatusDone    = "done"
	StatusFailed  = "failed"

	DetectorTCD = "TCD"
	DetectorFID = "FID"

	TempModeIsothermal = "isothermal"
)

var (
	ErrInvalidInput = errors.New("仿真输入参数无效")
	ErrNotFound     = errors.New("simulation run not found")
)

// ColumnParams defines isothermal column geometry and Van Deemter parameters (SI units).
type ColumnParams struct {
	ColumnLengthM    float64 `json:"column_length_m"`
	InnerDiameterM   float64 `json:"inner_diameter_m"`
	LinearVelocityMS float64 `json:"linear_velocity_m_s"`
	VanDeemterAM     float64 `json:"van_deemter_a_m"`
	VanDeemterBM2S   float64 `json:"van_deemter_b_m2_s"`
	VanDeemterCS     float64 `json:"van_deemter_c_s"`
	FlowMode         int32   `json:"flow_mode"`
}

// CarrierParams defines carrier gas physical properties (SI units).
type CarrierParams struct {
	Name               string  `json:"name"`
	MolarMassKgMol     float64 `json:"molar_mass_kg_mol"`
	ThermalCondWMK     float64 `json:"thermal_cond_w_m_k"`
	CarrierMassFlowKgS float64 `json:"carrier_mass_flow_kg_s"`
	TemperatureMode    string  `json:"temperature_mode"`
	ColumnTemperatureK float64 `json:"column_temperature_k"`
}

// ComponentParams defines a single analyte component (SI units).
// Peak area is specified in mole-fraction*s so that TCD receives mole fraction directly
// and FID receives mass fraction converted via each component's molar_mass_kg_mol.
type ComponentParams struct {
	Name                  string  `json:"name"`
	CapacityFactor        float64 `json:"capacity_factor"`
	PeakAreaMoleFractionS float64 `json:"peak_area_mole_fraction_s"`
	MolarMassKgMol        float64 `json:"molar_mass_kg_mol"`
	ThermalCondWMK        float64 `json:"thermal_cond_w_m_k"`
	EffectiveCarbonNumber float64 `json:"effective_carbon_number"`
}

// SamplingParams defines the time grid and seeded white noise (SI units).
type SamplingParams struct {
	StartTimeS        float64 `json:"start_time_s"`
	EndTimeS          float64 `json:"end_time_s"`
	SampleIntervalS   float64 `json:"sample_interval_s"`
	NoiseStddevSignal float64 `json:"noise_stddev_signal"`
	RandomSeed        uint64  `json:"random_seed"`
}

// DetectorParams selects either TCD (concentration-sensitive) or FID (mass-flow-sensitive).
// TCD and FID sensitivity parameters are strictly separate (no shared S_i).
type DetectorParams struct {
	Type                    string  `json:"type"`
	TimeConstantTauS        float64 `json:"time_constant_tau_s"`
	TcdSensitivityPerWMK    float64 `json:"tcd_sensitivity_per_w_m_k,omitempty"`
	BaselineOffsetMolMol    float64 `json:"baseline_offset_mol_mol,omitempty"`
	BaselineDriftMolMolPerS float64 `json:"baseline_drift_mol_mol_per_s,omitempty"`
	SaturationLimitMolMol   float64 `json:"saturation_limit_mol_mol,omitempty"`
	FidCarbonFactorPerECN   float64 `json:"fid_carbon_factor_per_ecn,omitempty"`
	BaselineOffsetKgS       float64 `json:"baseline_offset_kg_s,omitempty"`
	BaselineDriftKgSPerS    float64 `json:"baseline_drift_kg_s_per_s,omitempty"`
	SaturationLimitKgS      float64 `json:"saturation_limit_kg_s,omitempty"`
}

// SimulationInput is the full SI-unit payload for preview and run endpoints.
type SimulationInput struct {
	Column     ColumnParams      `json:"column"`
	Carrier    CarrierParams     `json:"carrier"`
	Components []ComponentParams `json:"components"`
	Sampling   SamplingParams    `json:"sampling"`
	Detector   DetectorParams    `json:"detector"`
}

// RunRequest triggers a persisted simulation run tied to an existing experiment.
// If Input is nil, the experiment's saved params_snapshot is loaded and used.
// If Input is non-nil, it is used for this run without overwriting prior run records.
type RunRequest struct {
	ExperimentID string           `json:"experiment_id"`
	Input        *SimulationInput `json:"input,omitempty"`
}

// ComponentResult holds per-component M0 and M1 metrics.
type ComponentResult struct {
	Name           string                      `json:"name"`
	M0             engineclient.M0ColumnResult `json:"m0"`
	M1             engineclient.M1PeakMetrics  `json:"m1"`
	DetectorGain   float64                     `json:"detector_gain"`
	IntegratedArea float64                     `json:"integrated_area"`
}

// ResolutionPair holds Rs between two adjacent components.
type ResolutionPair struct {
	Component1 string  `json:"component_1"`
	Component2 string  `json:"component_2"`
	Resolution float64 `json:"resolution"`
}

// SimulationResult is returned by preview and summarized in persisted runs.
type SimulationResult struct {
	ModelID        string            `json:"model_id"`
	ModelVersion   string            `json:"model_version"`
	EngineVersion  string            `json:"engine_version"`
	DetectorType   string            `json:"detector_type"`
	ResponseUnit   string            `json:"response_unit"`
	TimeS          []float64         `json:"time_s"`
	Response       []float64         `json:"response"`
	Components     []ComponentResult `json:"components"`
	Resolutions    []ResolutionPair  `json:"resolutions"`
	TotalArea      float64           `json:"total_area"`
	Saturated      bool              `json:"saturated"`
	SaturatedCount uint64            `json:"saturated_count"`
	ResultChecksum string            `json:"result_checksum"`
}

// Validate enforces SI domain bounds, finiteness, and V1.0 isothermal-only rules
// with Chinese physical explanations and valid ranges.
func (in SimulationInput) Validate() error {
	if err := checkFinitePos(
		"柱长 column_length_m",
		in.Column.ColumnLengthM,
		"柱长是物理长度，负值或零没有意义，且死时间 tM=L/u 和理论塔板数 N=L/H 无法计算",
		"> 0 m 的有限正数",
	); err != nil {
		return err
	}
	if err := checkFinitePos(
		"柱内径 column.inner_diameter_m",
		in.Column.InnerDiameterM,
		"毛细管内径决定截面积与流速换算（F=u·π·(dc/2)²）及压降计算，零或负值会导致除零或无效结果",
		"> 0 m 的有限正数（常见 0.0001～0.00053 m）",
	); err != nil {
		return err
	}
	if err := checkFinitePos(
		"线速度 linear_velocity_m_s",
		in.Column.LinearVelocityMS,
		"载气须正向流过色谱柱，零或负值会导致死时间 tM=L/u 和 Van Deemter 项 B/u 出现除零或负时间",
		"> 0 m/s 的有限正数",
	); err != nil {
		return err
	}
	if err := checkFiniteNonNeg(
		"涡流扩散项 van_deemter_a_m",
		in.Column.VanDeemterAM,
		"涡流扩散只会增加谱带展宽，负值没有物理意义且可能算出负塔板高度 H",
		">= 0 m 的有限实数",
	); err != nil {
		return err
	}
	if err := checkFinitePos(
		"纵向扩散项 van_deemter_b_m2_s",
		in.Column.VanDeemterBM2S,
		"分子纵向扩散系数恒为正，零或负值会导致最优线速度 u_opt=√(B/C) 无法求得有效正值",
		"> 0 m²/s 的有限正数",
	); err != nil {
		return err
	}
	if err := checkFinitePos(
		"传质阻力项 van_deemter_c_s",
		in.Column.VanDeemterCS,
		"传质阻力恒为正，零或负值会导致最优线速度 u_opt=√(B/C) 出现除零或虚数",
		"> 0 s 的有限正数",
	); err != nil {
		return err
	}
	if in.Column.FlowMode != engineclient.FlowModeConstantFlow &&
		in.Column.FlowMode != engineclient.FlowModeConstantPressure {
		return fmt.Errorf("%w: 流控模式 flow_mode 无效：V1.0 仅区分恒流与恒压两种载气控制工况；正确范围：1（恒流）或 2（恒压）", ErrInvalidInput)
	}

	tempMode := strings.ToLower(strings.TrimSpace(in.Carrier.TemperatureMode))
	if tempMode == "" {
		tempMode = TempModeIsothermal
	}
	if tempMode != TempModeIsothermal {
		return fmt.Errorf("%w: V1.0 只支持等温 temperature_mode：程序升温下 Van Deemter 方程的 A、B、C 会随温度变化，当前等温模型不适用；正确范围：仅支持 isothermal", ErrInvalidInput)
	}
	if err := checkFinitePos(
		"柱温 column_temperature_k",
		in.Carrier.ColumnTemperatureK,
		"开尔文零度是绝对零度，零或负温度在物理上不存在",
		"> 0 K 的有限正数",
	); err != nil {
		return err
	}
	if err := checkFinitePos(
		"载气摩尔质量 carrier.molar_mass_kg_mol",
		in.Carrier.MolarMassKgMol,
		"摩尔质量是物质固有质量属性，零或负值会导致摩尔分数与质量分数换算出现除零",
		"> 0 kg/mol 的有限正数",
	); err != nil {
		return err
	}

	if len(in.Components) == 0 {
		return fmt.Errorf("%w: 组分列表 components 不能为空：没有待测组分无法生成色谱峰与保留指标；正确范围：至少包含 1 个组分", ErrInvalidInput)
	}

	if err := checkFiniteAny(
		"采样开始时间 sampling.start_time_s",
		in.Sampling.StartTimeS,
		"NaN 或 Inf 无法构建有效采样时间轴",
		"有限实数（单位：s）",
	); err != nil {
		return err
	}
	if err := checkFiniteAny(
		"采样结束时间 sampling.end_time_s",
		in.Sampling.EndTimeS,
		"NaN 或 Inf 无法构建有效采样时间轴",
		"有限实数且大于 start_time_s（单位：s）",
	); err != nil {
		return err
	}
	if in.Sampling.EndTimeS <= in.Sampling.StartTimeS {
		return fmt.Errorf("%w: 采样结束时间 sampling.end_time_s 必须大于开始时间 start_time_s：否则时间窗口为零或倒流，没有采样点可算；正确范围：end_time_s > start_time_s（单位：s）", ErrInvalidInput)
	}
	if err := checkFinitePos(
		"采样间隔 sampling.sample_interval_s",
		in.Sampling.SampleIntervalS,
		"零或负步长会导致采样点数除零或时间轴倒流",
		"> 0 s 且不超过最窄峰 σ/5",
	); err != nil {
		return err
	}
	if err := checkFiniteNonNeg(
		"白噪声标准差 sampling.noise_stddev_signal",
		in.Sampling.NoiseStddevSignal,
		"标准差衡量噪声幅值，负值没有统计意义",
		">= 0 的有限实数",
	); err != nil {
		return err
	}

	detType := strings.ToUpper(strings.TrimSpace(in.Detector.Type))
	if detType != DetectorTCD && detType != DetectorFID {
		return fmt.Errorf("%w: 检测器类型 detector.type 只能是 TCD 或 FID：V1.0 只实现了浓度型 TCD 与质量型 FID 两种检测器模型；正确范围：TCD 或 FID", ErrInvalidInput)
	}
	if err := checkFiniteNonNeg(
		"检测器时间常数 detector.time_constant_tau_s",
		in.Detector.TimeConstantTauS,
		"负时间常数会导致一阶滞后响应 1-exp(-t/tau) 指数发散失稳",
		">= 0 s（0 表示无滞后）",
	); err != nil {
		return err
	}

	if detType == DetectorTCD {
		if err := checkFinitePos(
			"载气热导率 carrier.thermal_cond_w_m_k",
			in.Carrier.ThermalCondWMK,
			"TCD 依赖载气与组分的热导率差产生响应，零或负热导率没有物理意义",
			"> 0 W/(m·K) 的有限正数",
		); err != nil {
			return err
		}
		if err := checkFinitePos(
			"TCD 灵敏度 detector.tcd_sensitivity_per_w_m_k",
			in.Detector.TcdSensitivityPerWMK,
			"零或负灵敏度会导致响应消失或极性反转",
			"> 0 (m·K)/W 的有限正数",
		); err != nil {
			return err
		}
		if err := checkFinitePos(
			"TCD 饱和上限 detector.saturation_limit_mol_mol",
			in.Detector.SaturationLimitMolMol,
			"零或负上限会导致正常信号被错误钳制",
			"> 0 mol/mol 的有限正数",
		); err != nil {
			return err
		}
		if err := checkFiniteAny(
			"TCD 基线偏置 detector.baseline_offset_mol_mol",
			in.Detector.BaselineOffsetMolMol,
			"非有限偏置会污染整条色谱基线",
			"有限实数（单位：mol/mol）",
		); err != nil {
			return err
		}
		if err := checkFiniteAny(
			"TCD 基线漂移 detector.baseline_drift_mol_mol_per_s",
			in.Detector.BaselineDriftMolMolPerS,
			"非有限漂移率会导致基线计算溢出",
			"有限实数（单位：mol/(mol·s)）",
		); err != nil {
			return err
		}
	} else {
		if err := checkFinitePos(
			"载气质量流 carrier.carrier_mass_flow_kg_s",
			in.Carrier.CarrierMassFlowKgS,
			"FID 为质量流量型检测器，零或负质量流无法产生碳质量流响应",
			"> 0 kg/s 的有限正数",
		); err != nil {
			return err
		}
		if err := checkFinitePos(
			"FID 碳响应系数 detector.fid_carbon_factor_per_ecn",
			in.Detector.FidCarbonFactorPerECN,
			"零或负系数无法反映有效碳数对应的离子化响应",
			"> 0 的有限正数",
		); err != nil {
			return err
		}
		if err := checkFinitePos(
			"FID 饱和上限 detector.saturation_limit_kg_s",
			in.Detector.SaturationLimitKgS,
			"零或负上限会导致正常信号被错误钳制",
			"> 0 kg/s 的有限正数",
		); err != nil {
			return err
		}
		if err := checkFiniteAny(
			"FID 基线偏置 detector.baseline_offset_kg_s",
			in.Detector.BaselineOffsetKgS,
			"非有限偏置会污染整条色谱基线",
			"有限实数（单位：kg/s）",
		); err != nil {
			return err
		}
		if err := checkFiniteAny(
			"FID 基线漂移 detector.baseline_drift_kg_s_per_s",
			in.Detector.BaselineDriftKgSPerS,
			"非有限漂移率会导致基线计算溢出",
			"有限实数（单位：kg/s²）",
		); err != nil {
			return err
		}
	}

	for i, comp := range in.Components {
		tag := fmt.Sprintf("组分 #%d", i+1)
		if strings.TrimSpace(comp.Name) == "" {
			return fmt.Errorf("%w: %s 名称 components[%d].name 不能为空：组分名称用于标识各出峰与分离度配对结果；正确范围：非空字符串", ErrInvalidInput, tag, i)
		}
		if err := checkFiniteNonNeg(
			fmt.Sprintf("%s 容量因子 capacity_factor", tag),
			comp.CapacityFactor,
			"k' 是组分在固定相与流动相中的分配比，负值不存在，tR=tM(1+k') 会算出比死时间还短的保留时间",
			">= 0 的有限实数",
		); err != nil {
			return err
		}
		if err := checkFiniteNonNeg(
			fmt.Sprintf("%s 峰面积 peak_area_mole_fraction_s", tag),
			comp.PeakAreaMoleFractionS,
			"峰面积代表组分进样总量，负面积没有物理意义",
			">= 0 mol/mol·s 的有限实数",
		); err != nil {
			return err
		}
		if err := checkFinitePos(
			fmt.Sprintf("%s 摩尔质量 molar_mass_kg_mol", tag),
			comp.MolarMassKgMol,
			"零或负摩尔质量在物理上不存在，且无法完成摩尔分数与质量分数换算",
			"> 0 kg/mol 的有限正数",
		); err != nil {
			return err
		}
		if detType == DetectorTCD {
			if err := checkFinitePos(
				fmt.Sprintf("%s 热导率 thermal_cond_w_m_k", tag),
				comp.ThermalCondWMK,
				"TCD 依赖载气与组分热导率差计算灵敏度，零或负热导率没有物理意义",
				"> 0 W/(m·K) 的有限正数",
			); err != nil {
				return err
			}
		} else {
			if err := checkFinitePos(
				fmt.Sprintf("%s 有效碳数 effective_carbon_number", tag),
				comp.EffectiveCarbonNumber,
				"FID 响应正比于有效碳数，零或负值无法产生有效碳离子化信号",
				"> 0 的有限正数",
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkFinitePos(label string, v float64, reason, validRange string) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return fmt.Errorf("%w: %s 必须是有限正数：%s；正确范围：%s", ErrInvalidInput, label, reason, validRange)
	}
	return nil
}

func checkFiniteNonNeg(label string, v float64, reason, validRange string) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return fmt.Errorf("%w: %s 不能为负且须为有限数值：%s；正确范围：%s", ErrInvalidInput, label, reason, validRange)
	}
	return nil
}

func checkFiniteAny(label string, v float64, reason, validRange string) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%w: %s 必须为有限数值：%s；正确范围：%s", ErrInvalidInput, label, reason, validRange)
	}
	return nil
}
