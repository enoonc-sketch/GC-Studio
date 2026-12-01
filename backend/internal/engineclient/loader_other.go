//go:build !windows

package engineclient

import "runtime"

type unsupportedLoader struct{}

func newPlatformLoader() nativeLoader {
	return &unsupportedLoader{}
}

func (l *unsupportedLoader) Load(path string) error {
	return newError(
		ErrCodeUnsupportedOS,
		"syscall.NewLazyDLL is only supported on Windows (current GOOS="+runtime.GOOS+")",
		nil,
	)
}

func (l *unsupportedLoader) Version() (string, error) {
	return "", newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) AddScalar(a, b float64) (float64, error) {
	return 0, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ProcessArray(in, out []float64) error {
	return newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ComputeM0Column(in M0ColumnInput) (M0ColumnResult, error) {
	return M0ColumnResult{}, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ComputeM0Resolution(in M0ResolutionInput) (float64, error) {
	return 0, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) M1RequiredPoints(cfg M1Config) (int, error) {
	return 0, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) GenerateM1Chromatogram(cfg M1Config, peaks []M1PeakInput, outTimeS, outSignal []float64, outMetrics []M1PeakMetrics) error {
	return newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) IntegrateTrapezoid(timeS, signal []float64) (float64, error) {
	return 0, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ApplyM2TCD(cfg M2TcdConfig, timeS, moleFractionMolMol, outResponseMolMol []float64) (M2DetectorStats, error) {
	return M2DetectorStats{}, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ApplyM2FID(cfg M2FidConfig, timeS, massFractionKgKg, outResponseKgS []float64) (M2DetectorStats, error) {
	return M2DetectorStats{}, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ComputeP4JamesMartin(in P4JamesMartinInput) (P4JamesMartinResult, error) {
	return P4JamesMartinResult{}, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ComputeP4PressureDrop(in P4PressureDropInput) (P4PressureDropResult, error) {
	return P4PressureDropResult{}, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ComputeP4KovatsIndex(in P4KovatsInput) (float64, error) {
	return 0, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ComputeP4RetentionCorrected(in P4RetentionInput) (P4RetentionResult, error) {
	return P4RetentionResult{}, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ComputeP4KovatsInvert(in P4KovatsInvertInput) (P4KovatsInvertResult, error) {
	return P4KovatsInvertResult{}, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ComputeP4LriInvert(in P4LriInvertInput) (float64, error) {
	return 0, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) TpTotalDuration(prog TpProgram) (float64, error) {
	return 0, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) TpEvalTemperature(prog TpProgram, timeS float64) (float64, error) {
	return 0, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) TpVanTHoff(vth TpVanTHoffParams, tempK float64) (float64, error) {
	return 0, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) TpSimulatePeak(in TpSimulationInput) (TpSimulationResult, error) {
	return TpSimulationResult{}, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) EstimateDmFuller(in M3FullerInput) (float64, error) {
	return 0, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ComputeM3PlateHeight(in M3PlateInput) (M3PlateResult, error) {
	return M3PlateResult{}, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) ComputeM3Curve(baseIn M3PlateInput, velocitiesMS []float64, outH []float64) error {
	return newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) AnalyzeM4Peak(peak M4EmgPeakInput) (M4PeakAnalysis, error) {
	return M4PeakAnalysis{}, newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}

func (l *unsupportedLoader) GenerateM4Chromatogram(cfg M1Config, peaks []M4EmgPeakInput, outTimeS, outSignal []float64, outAnalyses []M4PeakAnalysis) error {
	return newError(ErrCodeUnsupportedOS, "native engine loading is only supported on Windows", nil)
}
