package engineclient

import (
	"fmt"
	"math"
	"sync"
)

// Status describes the current runtime state of the native C++ engine.
type Status struct {
	Loaded       bool   `json:"loaded"`
	LibraryPath  string `json:"library_path"`
	Version      string `json:"version,omitempty"`
	LastError    string `json:"last_error,omitempty"`
	LastErrCode  string `json:"last_error_code,omitempty"`
	ProbeChecked bool   `json:"probe_checked"`
	ProbePassed  bool   `json:"probe_passed"`
}

// Client manages loading and invoking the native gc_engine shared library.
type Client struct {
	mu          sync.RWMutex
	libraryPath string
	loader      nativeLoader
	loaded      bool
	version     string
	lastErr     *EngineError
	probeDone   bool
	probeOK     bool
}

type nativeLoader interface {
	Load(path string) error
	Version() (string, error)
	AddScalar(a, b float64) (float64, error)
	ProcessArray(in, out []float64) error
	ComputeM0Column(in M0ColumnInput) (M0ColumnResult, error)
	ComputeM0Resolution(in M0ResolutionInput) (float64, error)
	M1RequiredPoints(cfg M1Config) (int, error)
	GenerateM1Chromatogram(cfg M1Config, peaks []M1PeakInput, outTimeS, outSignal []float64, outMetrics []M1PeakMetrics) error
	IntegrateTrapezoid(timeS, signal []float64) (float64, error)
	ApplyM2TCD(cfg M2TcdConfig, timeS, moleFractionMolMol, outResponseMolMol []float64) (M2DetectorStats, error)
	ApplyM2FID(cfg M2FidConfig, timeS, massFractionKgKg, outResponseKgS []float64) (M2DetectorStats, error)
	ComputeP4JamesMartin(in P4JamesMartinInput) (P4JamesMartinResult, error)
	ComputeP4PressureDrop(in P4PressureDropInput) (P4PressureDropResult, error)
	ComputeP4KovatsIndex(in P4KovatsInput) (float64, error)
	ComputeP4RetentionCorrected(in P4RetentionInput) (P4RetentionResult, error)
	ComputeP4KovatsInvert(in P4KovatsInvertInput) (P4KovatsInvertResult, error)
	ComputeP4LriInvert(in P4LriInvertInput) (float64, error)
	TpTotalDuration(prog TpProgram) (float64, error)
	TpEvalTemperature(prog TpProgram, timeS float64) (float64, error)
	TpVanTHoff(vth TpVanTHoffParams, tempK float64) (float64, error)
	TpSimulatePeak(in TpSimulationInput) (TpSimulationResult, error)
	EstimateDmFuller(in M3FullerInput) (float64, error)
	ComputeM3PlateHeight(in M3PlateInput) (M3PlateResult, error)
	ComputeM3Curve(baseIn M3PlateInput, velocitiesMS []float64, outH []float64) error
	AnalyzeM4Peak(peak M4EmgPeakInput) (M4PeakAnalysis, error)
	GenerateM4Chromatogram(cfg M1Config, peaks []M4EmgPeakInput, outTimeS, outSignal []float64, outAnalyses []M4PeakAnalysis) error
}

// New creates an unloaded engine client targeting libraryPath.
func New(libraryPath string) *Client {
	return &Client{
		libraryPath: libraryPath,
		loader:      newPlatformLoader(),
	}
}

// Load loads the native library, reads engine version, and runs a scalar addition self-check.
func (c *Client) Load() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.libraryPath == "" {
		err := newError(ErrCodeLoadFailed, "engine library path is empty", nil)
		c.loaded = false
		c.lastErr = err
		return err
	}

	if err := c.loader.Load(c.libraryPath); err != nil {
		engErr := asEngineError(err, ErrCodeLoadFailed)
		c.loaded = false
		c.lastErr = engErr
		return engErr
	}

	ver, err := c.loader.Version()
	if err != nil {
		engErr := asEngineError(err, ErrCodeCallFailed)
		c.loaded = false
		c.lastErr = engErr
		return engErr
	}

	c.loaded = true
	c.version = ver
	c.lastErr = nil

	sum, probeErr := c.loader.AddScalar(1.25, 2.75)
	c.probeDone = true
	if probeErr != nil || math.Abs(sum-4.0) > 1e-12 {
		c.probeOK = false
		if probeErr != nil {
			c.lastErr = asEngineError(probeErr, ErrCodeCallFailed)
			return c.lastErr
		}
		c.lastErr = newError(ErrCodeCallFailed, "gc_add_scalar self-check mismatch", nil)
		return c.lastErr
	}
	c.probeOK = true
	return nil
}

// IsInitialized reports whether the native engine is loaded.
func (c *Client) IsInitialized() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.loaded
}

// Version returns the engine version reported by the native library.
func (c *Client) Version() (string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return "", c.lastErr
		}
		return "", newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}
	return c.version, nil
}

// AddScalar invokes the native scalar addition probe.
func (c *Client) AddScalar(a, b float64) (float64, error) {
	if math.IsNaN(a) || math.IsInf(a, 0) || math.IsNaN(b) || math.IsInf(b, 0) {
		return 0, newError(ErrCodeInvalidInput, "input values must be finite numbers", nil)
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return 0, c.lastErr
		}
		return 0, newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}

	res, err := c.loader.AddScalar(a, b)
	if err != nil {
		return 0, asEngineError(err, ErrCodeCallFailed)
	}
	if math.IsNaN(res) || math.IsInf(res, 0) {
		return 0, newError(ErrCodeCallFailed, "engine returned non-finite result", nil)
	}
	return res, nil
}

// ProcessArray passes Go-allocated input and output buffers to gc_process_array.
func (c *Client) ProcessArray(in, out []float64) error {
	if len(in) == 0 {
		return newError(ErrCodeZeroLength, "input array length must be greater than zero", nil)
	}
	if len(out) != len(in) {
		return newError(
			ErrCodeInvalidInput,
			fmt.Sprintf("output buffer length %d does not match input length %d", len(out), len(in)),
			nil,
		)
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.loaded {
		if c.lastErr != nil {
			return c.lastErr
		}
		return newError(ErrCodeNotLoaded, "engine is not loaded", nil)
	}

	if err := c.loader.ProcessArray(in, out); err != nil {
		return asEngineError(err, ErrCodeCallFailed)
	}
	return nil
}

// Status returns a snapshot of the engine client state.
func (c *Client) Status() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()

	st := Status{
		Loaded:       c.loaded,
		LibraryPath:  c.libraryPath,
		Version:      c.version,
		ProbeChecked: c.probeDone,
		ProbePassed:  c.probeOK,
	}
	if c.lastErr != nil {
		st.LastErrCode = c.lastErr.Code
		st.LastError = c.lastErr.Message
	}
	return st
}

func asEngineError(err error, fallbackCode string) *EngineError {
	if err == nil {
		return nil
	}
	if engErr, ok := err.(*EngineError); ok {
		return engErr
	}
	return newError(fallbackCode, err.Error(), err)
}
