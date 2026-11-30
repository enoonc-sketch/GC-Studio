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

// Validate checks finiteness, sampling bounds, and per-peak sampling resolution (dt <= sigma/5).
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
			return newError(ErrCodeInvalidInput, "all M1 config parameters must be finite numbers", nil)
		}
	}
	if cfg.SampleIntervalS <= 0 || cfg.EndTimeS <= cfg.StartTimeS || cfg.NoiseStddevSignal < 0 {
		return newError(ErrCodeOutOfRange, "M1 config parameters violate physical domain bounds", nil)
	}
	if len(peaks) == 0 {
		return newError(ErrCodeZeroLength, "at least one peak is required for M1 chromatogram generation", nil)
	}

	for i, p := range peaks {
		pVals := []float64{p.RetentionTimeS, p.SigmaS, p.PeakAreaSignalS, p.PeakHeightSignal}
		for _, v := range pVals {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return newError(ErrCodeInvalidInput, fmt.Sprintf("peak[%d] contains non-finite value", i), nil)
			}
		}
		if p.RetentionTimeS < 0 || p.SigmaS <= 0 {
			return newError(ErrCodeOutOfRange, fmt.Sprintf("peak[%d] retention_time_s must be >= 0 and sigma_s > 0", i), nil)
		}
		// Enforce dt <= sigma / 5.0 (>= 20 sample points across baseline width wb = 4*sigma).
		maxDt := (p.SigmaS / 5.0) * (1.0 + 1e-12)
		if cfg.SampleIntervalS > maxDt {
			return newError(
				ErrCodeCoarseSample,
				fmt.Sprintf("sample_interval_s (%g) is too coarse for peak[%d] sigma_s (%g); require dt <= sigma/5", cfg.SampleIntervalS, i, p.SigmaS),
				nil,
			)
		}
		switch p.SpecMode {
		case PeakSpecArea:
			if p.PeakAreaSignalS < 0 {
				return newError(ErrCodeOutOfRange, fmt.Sprintf("peak[%d] peak_area_signal_s must be >= 0", i), nil)
			}
		case PeakSpecHeight:
			if p.PeakHeightSignal < 0 {
				return newError(ErrCodeOutOfRange, fmt.Sprintf("peak[%d] peak_height_signal must be >= 0", i), nil)
			}
		default:
			return newError(ErrCodeOutOfRange, fmt.Sprintf("peak[%d] spec_mode must be area (1) or height (2)", i), nil)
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
		return 0, newError(ErrCodeOutOfRange, "time_s and signal must have matching length >= 2", nil)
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
