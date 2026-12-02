package instrument

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
)

const (
	ValveLoad   = "LOAD"
	ValveInject = "INJECT"

	SwitchNormal = "NORMAL"
	SwitchBypass = "BYPASS"

	PressureModePressure = "PRESSURE"
	PressureModeFlow     = "FLOW"

	StateIdle    = "IDLE"
	StateReady   = "READY"
	StateInject  = "INJECT"
	StateRunning = "RUNNING"
	StateCooling = "COOLING"
	StateAborted = "ABORTED"

	// Documented first-order approximation defaults (not calibrated to any specific real hardware).
	DefaultOvenKp             = 2.0
	DefaultOvenKi             = 0.05
	DefaultOvenKd             = 0.5
	DefaultOvenKHeat          = 20.0   // W / %
	DefaultOvenKLoss          = 4.0    // W / K
	DefaultOvenHeatCapacityC  = 200.0  // J / K
	DefaultOvenAmbientTempK   = 298.15 // 25 °C
	DefaultOvenTempTolK       = 1.0    // K
	DefaultOvenDtS            = 1.0    // s
	DefaultPressureTauS       = 2.0    // s
	DefaultPressureTolPa      = 500.0  // Pa
	DefaultDetectorTempTolK   = 2.0    // K
	DefaultDetectorLagTauS    = 10.0   // s (1st-order approximation, not hardware-calibrated)
	DefaultInjectTimeS        = 1.0    // s
	DefaultTimeScale          = 1.0
	MaxTimeScale              = 3600.0
	DefaultInstrumentConfigID = "default-gc"
)

var (
	ErrInvalidInput       = errors.New("虚拟仪器参数无效")
	ErrNotFound           = errors.New("运行记录或仪器配置不存在")
	ErrInstrumentBusy     = errors.New("仪器当前已有运行正在执行")
	ErrRunningNotComplete = errors.New("运行尚在执行中，暂无完整结果")
	ErrRunNotComplete     = errors.New("运行未正常完成，无结果数据")
)

func invalidFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrInvalidInput, detail, why, validRange)
}

// OvenConfig holds first-order thermal model & discrete PID parameters (SI units).
type OvenConfig struct {
	SetpointTempK  float64 `json:"setpoint_temp_k"`
	CurrentTempK   float64 `json:"current_temp_k"`
	PidKp          float64 `json:"pid_kp"`
	PidKi          float64 `json:"pid_ki"`
	PidKd          float64 `json:"pid_kd"`
	KHeat          float64 `json:"k_heat"`
	KLoss          float64 `json:"k_loss"`
	HeatCapacityC  float64 `json:"heat_capacity_c"`
	AmbientTempK   float64 `json:"ambient_temp_k"`
	TempToleranceK float64 `json:"temp_tolerance_k"`
	DtS            float64 `json:"dt_s"`
}

// PressureConfig holds inlet pressure setpoint & first-order lag parameters (SI units).
type PressureConfig struct {
	Mode              string  `json:"mode,omitempty"`
	TargetMassFlowKgS float64 `json:"target_mass_flow_kg_s,omitempty"`
	SetpointPa        float64 `json:"setpoint_pa"`
	CurrentPa         float64 `json:"current_pa"`
	LagTauS           float64 `json:"lag_tau_s"`
	TolerancePa       float64 `json:"tolerance_pa"`
}

// DetectorChannelConfig holds state and temperature readiness for one detector (TCD or FID).
type DetectorChannelConfig struct {
	Enabled        bool    `json:"enabled"`
	SetpointTempK  float64 `json:"setpoint_temp_k"`
	CurrentTempK   float64 `json:"current_temp_k"`
	TempToleranceK float64 `json:"temp_tolerance_k"`
	LagTauS        float64 `json:"lag_tau_s,omitempty"`
}

// IsReady returns true when the detector is enabled and within setpoint ± tolerance.
func (d DetectorChannelConfig) IsReady() bool {
	if !d.Enabled {
		return false
	}
	return math.Abs(d.CurrentTempK-d.SetpointTempK) <= d.TempToleranceK
}

// VirtualInstrumentConfig defines the full virtual GC configuration.
type VirtualInstrumentConfig struct {
	ID             string                `json:"id"`
	Oven           OvenConfig            `json:"oven"`
	Pressure       PressureConfig        `json:"pressure"`
	InjectionValve string                `json:"injection_valve"`
	SwitchingValve string                `json:"switching_valve"`
	TCD            DetectorChannelConfig `json:"tcd"`
	FID            DetectorChannelConfig `json:"fid"`
}

// DetectorStatusSnapshot summarizes one detector in the status snapshot.
type DetectorStatusSnapshot struct {
	Enabled       bool    `json:"enabled"`
	SetpointTempK float64 `json:"setpoint_temp_k"`
	CurrentTempK  float64 `json:"current_temp_k"`
	Ready         bool    `json:"ready"`
}

// InstrumentStatusSnapshot is returned by GET /api/v1/instrument.
type InstrumentStatusSnapshot struct {
	ID              string                 `json:"id"`
	State           string                 `json:"state"`
	OvenTempK       float64                `json:"oven_temp_k"`
	OvenSetpointK   float64                `json:"oven_setpoint_k"`
	PressurePa      float64                `json:"pressure_pa"`
	PressureSetPa   float64                `json:"pressure_setpoint_pa"`
	InjectionValve  string                 `json:"injection_valve"`
	SwitchingValve  string                 `json:"switching_valve"`
	TCD             DetectorStatusSnapshot `json:"tcd"`
	FID             DetectorStatusSnapshot `json:"fid"`
	Ready           bool                   `json:"ready"`
	NotReadyReasons []string               `json:"not_ready_reasons"`
}

// RunEvent records a single state transition with both simulation time and wall-clock time.
type RunEvent struct {
	Seq        int     `json:"seq"`
	SimTimeS   float64 `json:"sim_time_s"`
	RecordedAt string  `json:"recorded_at"`
	Event      string  `json:"event"`
	Detail     string  `json:"detail"`
}

// TrackingMetrics summarizes oven PID and pressure lag deviations during RUNNING.
type TrackingMetrics struct {
	MaxTempDeviationK       float64 `json:"max_temp_deviation_k"`
	RmseTempDeviationK      float64 `json:"rmse_temp_deviation_k"`
	SettlingTimeS           float64 `json:"settling_time_s"`
	MaxPressureDeviationPa  float64 `json:"max_pressure_deviation_pa"`
	RmsePressureDeviationPa float64 `json:"rmse_pressure_deviation_pa"`
	CoolingDurationS        float64 `json:"cooling_duration_s"`
}

// StartRunRequest is the payload for POST /api/v1/instrument/runs.
type StartRunRequest struct {
	Instrument   *VirtualInstrumentConfig          `json:"instrument,omitempty"`
	InjectTimeS  *float64                          `json:"inject_time_s,omitempty"`
	StandbyTempK *float64                          `json:"standby_temp_k,omitempty"`
	TimeScale    *float64                          `json:"time_scale,omitempty"`
	Simulation   simulation.ProgrammedPreviewInput `json:"simulation"`
}

// RunProgress holds live in-memory progress for a RUNNING virtual GC run.
type RunProgress struct {
	SimulatedTimeS  float64 `json:"simulated_time_s"`
	TotalDurationS  float64 `json:"total_duration_s"`
	Phase           string  `json:"phase"`
	CurrentTempK    float64 `json:"current_temp_k"`
	CurrentPressPa  float64 `json:"current_pressure_pa"`
	CurrentTcdTempK float64 `json:"current_tcd_temp_k"`
	CurrentFidTempK float64 `json:"current_fid_temp_k"`
}

// StartRunAsyncResponse is returned by POST /api/v1/instrument/runs with 202 Accepted.
type StartRunAsyncResponse struct {
	ID                 string  `json:"id"`
	InstrumentID       string  `json:"instrument_id"`
	Status             string  `json:"status"`
	TimeScale          float64 `json:"time_scale"`
	EstimatedDurationS float64 `json:"estimated_duration_s"`
}

// RunResultPayload holds the persisted full result returned by GET /api/v1/instrument/runs/{id}/result.
type RunResultPayload struct {
	RunID          string                                 `json:"run_id"`
	DetectorType   string                                 `json:"detector_type"`
	ResponseUnit   string                                 `json:"response_unit"`
	TimeS          []float64                              `json:"time_s"`
	Response       []float64                              `json:"response"`
	OvenTrajectory OvenTrajectory                         `json:"oven_trajectory"`
	Metrics        TrackingMetrics                        `json:"metrics"`
	PeaksSummary   []simulation.ProgrammedComponentResult `json:"peaks_summary"`
}

// RunRecord holds persisted run metadata, events, metrics, and peak summary (no full arrays).
type RunRecord struct {
	ID           string                                 `json:"id"`
	InstrumentID string                                 `json:"instrument_id"`
	Status       string                                 `json:"status"`
	Progress     *RunProgress                           `json:"progress,omitempty"`
	TempProgram  simulation.TemperatureProgramInput     `json:"temperature_program"`
	Metrics      TrackingMetrics                        `json:"metrics"`
	PeaksSummary []simulation.ProgrammedComponentResult `json:"peaks_summary"`
	Events       []RunEvent                             `json:"events"`
	CreatedAt    string                                 `json:"created_at"`
}

// OvenTrajectory holds the sampled setpoint/actual oven temperature and inlet pressure series.
type OvenTrajectory struct {
	TimeS            []float64 `json:"time_s"`
	SetpointTempK    []float64 `json:"setpoint_temp_k"`
	ActualTempK      []float64 `json:"actual_temp_k"`
	ActualPressurePa []float64 `json:"actual_pressure_pa"`
	ActualTcdTempK   []float64 `json:"actual_tcd_temp_k"`
	ActualFidTempK   []float64 `json:"actual_fid_temp_k"`
}

// StartRunResponse is returned synchronously by POST /api/v1/instrument/runs,
// including full chromatogram time_s and response arrays.
type StartRunResponse struct {
	RunRecord
	DetectorType   string         `json:"detector_type"`
	ResponseUnit   string         `json:"response_unit"`
	TimeS          []float64      `json:"time_s"`
	Response       []float64      `json:"response"`
	OvenTrajectory OvenTrajectory `json:"oven_trajectory"`
}

// DefaultInstrumentConfig returns a ready-to-run first-order virtual GC configuration.
func DefaultInstrumentConfig() VirtualInstrumentConfig {
	return VirtualInstrumentConfig{
		ID: DefaultInstrumentConfigID,
		Oven: OvenConfig{
			SetpointTempK:  353.15,
			CurrentTempK:   353.15,
			PidKp:          DefaultOvenKp,
			PidKi:          DefaultOvenKi,
			PidKd:          DefaultOvenKd,
			KHeat:          DefaultOvenKHeat,
			KLoss:          DefaultOvenKLoss,
			HeatCapacityC:  DefaultOvenHeatCapacityC,
			AmbientTempK:   DefaultOvenAmbientTempK,
			TempToleranceK: DefaultOvenTempTolK,
			DtS:            DefaultOvenDtS,
		},
		Pressure: PressureConfig{
			Mode:        PressureModePressure,
			SetpointPa:  151987.5,
			CurrentPa:   151987.5,
			LagTauS:     DefaultPressureTauS,
			TolerancePa: DefaultPressureTolPa,
		},
		InjectionValve: ValveLoad,
		SwitchingValve: SwitchNormal,
		TCD: DetectorChannelConfig{
			Enabled:        true,
			SetpointTempK:  473.15,
			CurrentTempK:   473.15,
			TempToleranceK: DefaultDetectorTempTolK,
			LagTauS:        DefaultDetectorLagTauS,
		},
		FID: DetectorChannelConfig{
			Enabled:        false,
			SetpointTempK:  523.15,
			CurrentTempK:   523.15,
			TempToleranceK: DefaultDetectorTempTolK,
			LagTauS:        DefaultDetectorLagTauS,
		},
	}
}

func (c *VirtualInstrumentConfig) ApplyDefaults() {
	if strings.TrimSpace(c.ID) == "" {
		c.ID = DefaultInstrumentConfigID
	}
	if c.Oven.KHeat == 0 {
		c.Oven.KHeat = DefaultOvenKHeat
	}
	if c.Oven.KLoss == 0 {
		c.Oven.KLoss = DefaultOvenKLoss
	}
	if c.Oven.HeatCapacityC == 0 {
		c.Oven.HeatCapacityC = DefaultOvenHeatCapacityC
	}
	if c.Oven.AmbientTempK == 0 {
		c.Oven.AmbientTempK = DefaultOvenAmbientTempK
	}
	if c.Oven.TempToleranceK == 0 {
		c.Oven.TempToleranceK = DefaultOvenTempTolK
	}
	if c.Oven.DtS == 0 {
		c.Oven.DtS = DefaultOvenDtS
	}
	c.Pressure.Mode = strings.ToUpper(strings.TrimSpace(c.Pressure.Mode))
	if c.Pressure.Mode == "" {
		c.Pressure.Mode = PressureModePressure
	}
	if c.Pressure.LagTauS == 0 {
		c.Pressure.LagTauS = DefaultPressureTauS
	}
	if c.Pressure.TolerancePa == 0 {
		c.Pressure.TolerancePa = DefaultPressureTolPa
	}
	if c.TCD.TempToleranceK == 0 {
		c.TCD.TempToleranceK = DefaultDetectorTempTolK
	}
	if c.TCD.LagTauS == 0 {
		c.TCD.LagTauS = DefaultDetectorLagTauS
	}
	if c.FID.TempToleranceK == 0 {
		c.FID.TempToleranceK = DefaultDetectorTempTolK
	}
	if c.FID.LagTauS == 0 {
		c.FID.LagTauS = DefaultDetectorLagTauS
	}
	c.InjectionValve = strings.ToUpper(strings.TrimSpace(c.InjectionValve))
	if c.InjectionValve == "" {
		c.InjectionValve = ValveLoad
	}
	c.SwitchingValve = strings.ToUpper(strings.TrimSpace(c.SwitchingValve))
	if c.SwitchingValve == "" {
		c.SwitchingValve = SwitchNormal
	}
}

func checkFinitePos(label string, v float64, why, validRange string) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return invalidFmt(label+"必须为有限正数", why, validRange)
	}
	return nil
}

func (c VirtualInstrumentConfig) Validate() error {
	if err := checkFinitePos("烤箱设定温度 oven.setpoint_temp_k", c.Oven.SetpointTempK, "绝对温度不能为零或负", "> 0 K 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("烤箱当前温度 oven.current_temp_k", c.Oven.CurrentTempK, "绝对温度不能为零或负", "> 0 K 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("PID 比例增益 oven.pid_kp", c.Oven.PidKp, "比例增益非正会导致温控回路无驱动或正反馈失稳", "> 0 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("PID 积分增益 oven.pid_ki", c.Oven.PidKi, "积分增益非正无法消除稳态温差或导致失稳", "> 0 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("PID 微分增益 oven.pid_kd", c.Oven.PidKd, "微分增益非正无法提供阻尼或导致发散", "> 0 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("加热系数 oven.k_heat", c.Oven.KHeat, "加热系数须为正才能提供正向热功率", "> 0 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("散热系数 oven.k_loss", c.Oven.KLoss, "散热系数须为正才能反映向环境散热", "> 0 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("烤箱热容 oven.heat_capacity_c", c.Oven.HeatCapacityC, "热容不能为零或负，否则 dT/dt 除零", "> 0 J/K 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("环境温度 oven.ambient_temp_k", c.Oven.AmbientTempK, "绝对温度不能为零或负", "> 0 K 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("烤箱温度容差 oven.temp_tolerance_k", c.Oven.TempToleranceK, "容差须为正才能判定稳定窗口", "> 0 K 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("离散步长 oven.dt_s", c.Oven.DtS, "零或负步长无法推进离散时间步", "> 0 s 的有限正数（默认 1.0 s）"); err != nil {
		return err
	}

	if c.Pressure.Mode != PressureModePressure && c.Pressure.Mode != PressureModeFlow {
		return invalidFmt("压力/流控模式 pressure.mode 无效", "仅支持恒压（PRESSURE）与恒流（FLOW）两种控制模式", "PRESSURE 或 FLOW")
	}
	if c.Pressure.Mode == PressureModeFlow {
		if err := checkFinitePos("目标质量流量 pressure.target_mass_flow_kg_s", c.Pressure.TargetMassFlowKgS, "恒流模式下须指定正向载气质量流量才能反解进口压力 Pi(t)", "> 0 kg/s 的有限正数"); err != nil {
			return err
		}
	}
	if err := checkFinitePos("进口压力设定值 pressure.setpoint_pa", c.Pressure.SetpointPa, "绝对压力不能为零或负", "> 0 Pa 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("进口当前压力 pressure.current_pa", c.Pressure.CurrentPa, "绝对压力不能为零或负", "> 0 Pa 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("压力滞后时间常数 pressure.lag_tau_s", c.Pressure.LagTauS, "零或负时间常数会导致一阶滞后公式失效", "> 0 s 的有限正数（默认 2.0 s）"); err != nil {
		return err
	}
	if err := checkFinitePos("压力容差 pressure.tolerance_pa", c.Pressure.TolerancePa, "容差须为正才能判定压力稳定", "> 0 Pa 的有限正数"); err != nil {
		return err
	}

	if c.InjectionValve != ValveLoad && c.InjectionValve != ValveInject {
		return invalidFmt("进样阀位置 injection_valve 无效", "进样阀仅有装样与进样两个物理工位", "LOAD 或 INJECT")
	}
	if c.SwitchingValve != SwitchNormal && c.SwitchingValve != SwitchBypass {
		return invalidFmt("柱切换阀位置 switching_valve 无效", "柱切换阀仅有正常流路与旁路两个物理工位", "NORMAL 或 BYPASS")
	}

	if err := checkFinitePos("TCD 设定温度 tcd.setpoint_temp_k", c.TCD.SetpointTempK, "绝对温度不能为零或负", "> 0 K 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("TCD 当前温度 tcd.current_temp_k", c.TCD.CurrentTempK, "绝对温度不能为零或负", "> 0 K 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("TCD 热滞后时间常数 tcd.lag_tau_s", c.TCD.LagTauS, "零或负时间常数会导致一阶热滞后公式失效", "> 0 s 的有限正数（默认 10.0 s）"); err != nil {
		return err
	}
	if err := checkFinitePos("FID 设定温度 fid.setpoint_temp_k", c.FID.SetpointTempK, "绝对温度不能为零或负", "> 0 K 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("FID 当前温度 fid.current_temp_k", c.FID.CurrentTempK, "绝对温度不能为零或负", "> 0 K 的有限正数"); err != nil {
		return err
	}
	if err := checkFinitePos("FID 热滞后时间常数 fid.lag_tau_s", c.FID.LagTauS, "零或负时间常数会导致一阶热滞后公式失效", "> 0 s 的有限正数（默认 10.0 s）"); err != nil {
		return err
	}
	return nil
}

// CheckReadiness verifies all 5 pre-run conditions for the target detector type ("TCD" or "FID").
func (c VirtualInstrumentConfig) CheckReadiness(detectorType string) []string {
	var reasons []string

	if math.Abs(c.Oven.CurrentTempK-c.Oven.SetpointTempK) > c.Oven.TempToleranceK {
		reasons = append(reasons, fmt.Sprintf(
			"烤箱温度未就绪（当前 %.2f K，设定 %.2f K）：炉温未进入设定值 ±%.2f K 稳定窗口会导致初始保留时间漂移；正确范围：%.2f ～ %.2f K",
			c.Oven.CurrentTempK, c.Oven.SetpointTempK, c.Oven.TempToleranceK,
			c.Oven.SetpointTempK-c.Oven.TempToleranceK, c.Oven.SetpointTempK+c.Oven.TempToleranceK,
		))
	}

	if c.Pressure.Mode != PressureModeFlow && math.Abs(c.Pressure.CurrentPa-c.Pressure.SetpointPa) > c.Pressure.TolerancePa {
		reasons = append(reasons, fmt.Sprintf(
			"进口压力未稳定（当前 %.1f Pa，设定 %.1f Pa）：载气压力波动超出 ±%.1f Pa 容差会导致线速度与死时间不稳定；正确范围：%.1f ～ %.1f Pa",
			c.Pressure.CurrentPa, c.Pressure.SetpointPa, c.Pressure.TolerancePa,
			c.Pressure.SetpointPa-c.Pressure.TolerancePa, c.Pressure.SetpointPa+c.Pressure.TolerancePa,
		))
	}

	det := strings.ToUpper(strings.TrimSpace(detectorType))
	if det == "TCD" {
		if !c.TCD.Enabled {
			reasons = append(reasons, "TCD 检测器未开启：检测器关闭时无法采集浓度信号；正确范围：将 tcd.enabled 设为 true 且升温至设定温度 ±容差内")
		} else if !c.TCD.IsReady() {
			reasons = append(reasons, fmt.Sprintf(
				"TCD 检测器温度未就绪（当前 %.2f K，设定 %.2f K）：热导池温度未稳定会导致基线剧烈漂移；正确范围：%.2f ～ %.2f K",
				c.TCD.CurrentTempK, c.TCD.SetpointTempK,
				c.TCD.SetpointTempK-c.TCD.TempToleranceK, c.TCD.SetpointTempK+c.TCD.TempToleranceK,
			))
		}
	} else if det == "FID" {
		if !c.FID.Enabled {
			reasons = append(reasons, "FID 检测器未开启：检测器关闭时无法产生氢火焰离子化信号；正确范围：将 fid.enabled 设为 true 且升温至设定温度 ±容差内")
		} else if !c.FID.IsReady() {
			reasons = append(reasons, fmt.Sprintf(
				"FID 检测器温度未就绪（当前 %.2f K，设定 %.2f K）：检测器温度未达标易产生冷凝与信号失真；正确范围：%.2f ～ %.2f K",
				c.FID.CurrentTempK, c.FID.SetpointTempK,
				c.FID.SetpointTempK-c.FID.TempToleranceK, c.FID.SetpointTempK+c.FID.TempToleranceK,
			))
		}
	} else {
		if !c.TCD.IsReady() && !c.FID.IsReady() {
			reasons = append(reasons, "检测器未就绪：TCD 与 FID 均未同时满足已开启且温度到达设定值 ±容差；正确范围：至少开启一个检测器并使其温度处于设定值 ±容差内")
		}
	}

	if c.InjectionValve != ValveLoad {
		reasons = append(reasons, fmt.Sprintf(
			"进样阀当前位于 %s：启动进样周期前样品定量环必须处于装样位置；正确范围：injection_valve 须为 LOAD",
			c.InjectionValve,
		))
	}

	if c.SwitchingValve != SwitchNormal {
		reasons = append(reasons, fmt.Sprintf(
			"柱切换阀当前位于 %s：旁路工位仅用于吹扫或系统检查，不可用于正常色谱分离运行；正确范围：switching_valve 须为 NORMAL",
			c.SwitchingValve,
		))
	}

	return reasons
}

// Snapshot builds the current InstrumentStatusSnapshot.
func (c VirtualInstrumentConfig) Snapshot() InstrumentStatusSnapshot {
	reasons := c.CheckReadiness("")
	ready := len(reasons) == 0
	state := StateIdle
	if ready {
		state = StateReady
	}
	if reasons == nil {
		reasons = []string{}
	}
	return InstrumentStatusSnapshot{
		ID:             c.ID,
		State:          state,
		OvenTempK:      c.Oven.CurrentTempK,
		OvenSetpointK:  c.Oven.SetpointTempK,
		PressurePa:     c.Pressure.CurrentPa,
		PressureSetPa:  c.Pressure.SetpointPa,
		InjectionValve: c.InjectionValve,
		SwitchingValve: c.SwitchingValve,
		TCD: DetectorStatusSnapshot{
			Enabled:       c.TCD.Enabled,
			SetpointTempK: c.TCD.SetpointTempK,
			CurrentTempK:  c.TCD.CurrentTempK,
			Ready:         c.TCD.IsReady(),
		},
		FID: DetectorStatusSnapshot{
			Enabled:       c.FID.Enabled,
			SetpointTempK: c.FID.SetpointTempK,
			CurrentTempK:  c.FID.CurrentTempK,
			Ready:         c.FID.IsReady(),
		},
		Ready:           ready,
		NotReadyReasons: reasons,
	}
}
