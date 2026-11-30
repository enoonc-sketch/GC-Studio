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
