package engineclient

import (
	"fmt"
	"math"
)

const (
	PeakSpecArea   int32 = 1
	PeakSpecHeight int32 = 2
)

// M1PeakInput mirrors C struct GcM1PeakInput (strict SI units).
type M1PeakInput struct {
	RetentionTimeS   float64 `json:"retention_time_s"`
	SigmaS           float64 `json:"sigma_s"`
	PeakAreaSignalS  float64 `json:"peak_area_signal_s"`
	PeakHeightSignal float64 `json:"peak_height_signal"`
	SpecMode         int32   `json:"spec_mode"`
	Reserved         int32   `json:"-"`
}

// M1PeakMetrics mirrors C struct GcM1PeakMetrics (strict SI units).
type M1PeakMetrics struct {
	RetentionTimeS   float64 `json:"retention_time_s"`
	SigmaS           float64 `json:"sigma_s"`
	PeakWidthBaseS   float64 `json:"peak_width_base_s"`
	PeakWidthHalfS   float64 `json:"peak_width_half_s"`
	PeakAreaSignalS  float64 `json:"peak_area_signal_s"`
	PeakHeightSignal float64 `json:"peak_height_signal"`
}

// M1Config mirrors C struct GcM1Config (strict SI units).
type M1Config struct {
	StartTimeS        float64 `json:"start_time_s"`
	EndTimeS          float64 `json:"end_time_s"`
	SampleIntervalS   float64 `json:"sample_interval_s"`
	BaselineSignal    float64 `json:"baseline_signal"`
	NoiseStddevSignal float64 `json:"noise_stddev_signal"`
	RandomSeed        uint64  `json:"random_seed"`
}

// M1ChromatogramResult holds Go-allocated output arrays and per-peak analytical metrics.
type M1ChromatogramResult struct {
	TimeS   []float64       `json:"time_s"`
	Signal  []float64       `json:"signal"`
	Metrics []M1PeakMetrics `json:"metrics"`
}

// ValidateM1Inputs checks finiteness, sampling bounds, and per-peak sampling resolution (dt <= sigma/5).
func ValidateM1Inputs(cfg M1Config, peaks []M1PeakInput) error {
	cfgVals := []float64{
		cfg.StartTimeS,
		cfg.EndTimeS,
		cfg.SampleIntervalS,
		cfg.BaselineSignal,
		cfg.NoiseStddevSignal,
	}
	for _, v := range cfgVals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return newError(ErrCodeInvalidInput, "M1 采样配置包含 NaN/Inf：非有限数值无法构建时间轴与高斯峰；正确范围：所有配置项均须为有限实数", nil)
		}
	}
	if cfg.EndTimeS <= cfg.StartTimeS {
		return newError(ErrCodeOutOfRange, "采样结束时间 end_time_s 必须大于开始时间 start_time_s：否则没有采样点可生成色谱曲线；正确范围：end_time_s > start_time_s", nil)
	}
	if cfg.SampleIntervalS <= 0 {
		return newError(ErrCodeOutOfRange, "采样间隔 sample_interval_s 必须是正数：零或负步长会导致采样点数除零或时间轴倒流；正确范围：> 0 s", nil)
	}
	if cfg.NoiseStddevSignal < 0 {
		return newError(ErrCodeOutOfRange, "噪声标准差 noise_stddev_signal 不能为负：标准差衡量噪声幅值，负值没有统计意义；正确范围：>= 0", nil)
	}
	if len(peaks) == 0 {
		return newError(ErrCodeZeroLength, "峰列表不能为空：没有组分峰无法生成 M1 高斯色谱图；正确范围：至少包含 1 个峰", nil)
	}

	for i, p := range peaks {
		pVals := []float64{p.RetentionTimeS, p.SigmaS, p.PeakAreaSignalS, p.PeakHeightSignal}
		for _, v := range pVals {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return newError(ErrCodeInvalidInput, fmt.Sprintf("第 %d 个峰包含 NaN/Inf：非有限峰参数无法计算高斯分布；正确范围：所有峰参数均须为有限实数", i+1), nil)
			}
		}
		if p.RetentionTimeS < 0 {
			return newError(ErrCodeOutOfRange, fmt.Sprintf("第 %d 个峰保留时间 retention_time_s 不能为负：色谱峰不可能在进样之前出峰；正确范围：>= 0 s", i+1), nil)
		}
		if p.SigmaS <= 0 {
			return newError(ErrCodeOutOfRange, fmt.Sprintf("第 %d 个峰标准差 sigma_s 必须是正数：零或负峰宽会导致高斯函数分母 2σ² 除零或发散；正确范围：> 0 s", i+1), nil)
		}
		maxDt := (p.SigmaS / 5.0) * (1.0 + 1e-12)
		if cfg.SampleIntervalS > maxDt {
			return newError(
				ErrCodeCoarseSample,
				fmt.Sprintf("采样间隔 sample_interval_s (%g s) 对第 %d 个峰（sigma=%g s）过粗：每个基线峰宽 wb=4σ 采样点数少于 20 个，会导致峰形失真且梯形积分面积误差超标；正确范围：dt <= %.6g s（即 <= σ/5）", cfg.SampleIntervalS, i+1, p.SigmaS, p.SigmaS/5.0),
				nil,
			)
		}
		switch p.SpecMode {
		case PeakSpecArea:
			if p.PeakAreaSignalS < 0 {
				return newError(ErrCodeOutOfRange, fmt.Sprintf("第 %d 个峰面积 peak_area_signal_s 不能为负：负面积没有物理意义；正确范围：>= 0", i+1), nil)
			}
		case PeakSpecHeight:
			if p.PeakHeightSignal < 0 {
				return newError(ErrCodeOutOfRange, fmt.Sprintf("第 %d 个峰高 peak_height_signal 不能为负：负峰高没有物理意义；正确范围：>= 0", i+1), nil)
			}
		default:
			return newError(ErrCodeOutOfRange, fmt.Sprintf("第 %d 个峰指定模式 spec_mode 无效：仅支持按峰面积或按峰高定义高斯峰；正确范围：1（峰面积）或 2（峰高）", i+1), nil)
		}
	}
	return nil
}

// GenerateM1Chromatogram allocates output slices in Go and populates them via the native engine.
func (c *Client) GenerateM1Chromatogram(cfg M1Config, peaks []M1PeakInput) (M1ChromatogramResult, error) {
	if err := ValidateM1Inputs(cfg, peaks); err != nil {
		return M1ChromatogramResult{}, err
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return M1ChromatogramResult{}, c.lastErr
		}
		return M1ChromatogramResult{}, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}

	nPts, err := c.loader.M1RequiredPoints(cfg)
	if err != nil {
		return M1ChromatogramResult{}, asEngineError(err, ErrCodeCallFailed)
	}

	timeS := make([]float64, nPts)
	signal := make([]float64, nPts)
	metrics := make([]M1PeakMetrics, len(peaks))

	if err := c.loader.GenerateM1Chromatogram(cfg, peaks, timeS, signal, metrics); err != nil {
		return M1ChromatogramResult{}, asEngineError(err, ErrCodeCallFailed)
	}
	return M1ChromatogramResult{
		TimeS:   timeS,
		Signal:  signal,
		Metrics: metrics,
	}, nil
}

// IntegrateTrapezoid computes the numerical trapezoidal integral of signal over timeS via the native engine.
func (c *Client) IntegrateTrapezoid(timeS, signal []float64) (float64, error) {
	if len(timeS) < 2 || len(signal) != len(timeS) {
		return 0, newError(ErrCodeOutOfRange, "梯形积分输入数组长度无效：至少需要 2 个等长采样点才能构成积分区间；正确范围：len(time_s) == len(signal) >= 2", nil)
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return 0, c.lastErr
		}
		return 0, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}

	area, err := c.loader.IntegrateTrapezoid(timeS, signal)
	if err != nil {
		return 0, asEngineError(err, ErrCodeCallFailed)
	}
	if math.IsNaN(area) || math.IsInf(area, 0) {
		return 0, newError(ErrCodeCallFailed, "engine returned non-finite integrated area", nil)
	}
	return area, nil
}
