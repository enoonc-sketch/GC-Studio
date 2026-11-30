//go:build windows

package engineclient

import (
	"bytes"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	cOK              = 0
	cErrNullPtr      = -1
	cErrInvalidNum   = -2
	cErrInternal     = -3
	cErrZeroLength   = -4
	cErrOutOfRange   = -5
	cErrCoarseSample = -6
)

type windowsLoader struct {
	dll              *syscall.LazyDLL
	procVersion      *syscall.LazyProc
	procVersionCopy  *syscall.LazyProc
	procAddPtr       *syscall.LazyProc
	procProcessArray *syscall.LazyProc
	procM0Column     *syscall.LazyProc
	procM0Resolution *syscall.LazyProc
	procM1ReqPoints  *syscall.LazyProc
	procM1Generate   *syscall.LazyProc
	procM1Integrate  *syscall.LazyProc
	procM2TCD        *syscall.LazyProc
	procM2FID        *syscall.LazyProc
}

func newPlatformLoader() nativeLoader {
	return &windowsLoader{}
}

func (l *windowsLoader) Load(path string) error {
	dll := syscall.NewLazyDLL(path)
	if err := dll.Load(); err != nil {
		return newError(ErrCodeLoadFailed, fmt.Sprintf("failed to load DLL %q", path), err)
	}

	findProc := func(name string) (*syscall.LazyProc, error) {
		p := dll.NewProc(name)
		if err := p.Find(); err != nil {
			return nil, newError(ErrCodeSymbolMissing, fmt.Sprintf("symbol %s not found in DLL", name), err)
		}
		return p, nil
	}

	var err error
	if l.procVersion, err = findProc("gc_version"); err != nil {
		return err
	}
	if l.procVersionCopy, err = findProc("gc_version_copy"); err != nil {
		return err
	}
	if l.procAddPtr, err = findProc("gc_add_scalar_ptr"); err != nil {
		return err
	}
	if l.procProcessArray, err = findProc("gc_process_array"); err != nil {
		return err
	}
	if l.procM0Column, err = findProc("gc_m0_compute_column"); err != nil {
		return err
	}
	if l.procM0Resolution, err = findProc("gc_m0_compute_resolution"); err != nil {
		return err
	}
	if l.procM1ReqPoints, err = findProc("gc_m1_required_points"); err != nil {
		return err
	}
	if l.procM1Generate, err = findProc("gc_m1_generate_chromatogram"); err != nil {
		return err
	}
	if l.procM1Integrate, err = findProc("gc_m1_integrate_trapezoid"); err != nil {
		return err
	}
	if l.procM2TCD, err = findProc("gc_m2_apply_tcd"); err != nil {
		return err
	}
	if l.procM2FID, err = findProc("gc_m2_apply_fid"); err != nil {
		return err
	}

	l.dll = dll
	return nil
}

func (l *windowsLoader) Version() (string, error) {
	if l.procVersionCopy == nil {
		return "", newError(ErrCodeNotLoaded, "gc_version_copy proc is not initialized", nil)
	}
	buf := make([]byte, 64)
	r1, _, _ := l.procVersionCopy.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	runtime.KeepAlive(buf)

	rc := int32(r1)
	if rc != cOK {
		return "", mapReturnCode("gc_version_copy", rc)
	}
	if idx := bytes.IndexByte(buf, 0); idx >= 0 {
		return string(buf[:idx]), nil
	}
	return string(buf), nil
}

func (l *windowsLoader) AddScalar(a, b float64) (float64, error) {
	if l.procAddPtr == nil {
		return 0, newError(ErrCodeNotLoaded, "gc_add_scalar_ptr proc is not initialized", nil)
	}
	var out float64
	r1, _, _ := l.procAddPtr.Call(
		uintptr(unsafe.Pointer(&a)),
		uintptr(unsafe.Pointer(&b)),
		uintptr(unsafe.Pointer(&out)),
	)
	rc := int32(r1)
	if rc != cOK {
		return 0, mapReturnCode("gc_add_scalar_ptr", rc)
	}
	return out, nil
}

func (l *windowsLoader) ProcessArray(in, out []float64) error {
	if l.procProcessArray == nil {
		return newError(ErrCodeNotLoaded, "gc_process_array proc is not initialized", nil)
	}
	if len(in) == 0 || len(out) == 0 {
		return newError(ErrCodeZeroLength, "array length must be greater than zero", nil)
	}
	r1, _, _ := l.procProcessArray.Call(
		uintptr(unsafe.Pointer(&in[0])),
		uintptr(len(in)),
		uintptr(unsafe.Pointer(&out[0])),
	)
	runtime.KeepAlive(in)
	runtime.KeepAlive(out)

	rc := int32(r1)
	if rc != cOK {
		return mapReturnCode("gc_process_array", rc)
	}
	return nil
}

func (l *windowsLoader) ComputeM0Column(in M0ColumnInput) (M0ColumnResult, error) {
	if l.procM0Column == nil {
		return M0ColumnResult{}, newError(ErrCodeNotLoaded, "gc_m0_compute_column proc is not initialized", nil)
	}
	var out M0ColumnResult
	r1, _, _ := l.procM0Column.Call(
		uintptr(unsafe.Pointer(&in)),
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(&in)
	runtime.KeepAlive(&out)

	rc := int32(r1)
	if rc != cOK {
		return M0ColumnResult{}, mapReturnCode("gc_m0_compute_column", rc)
	}
	return out, nil
}

func (l *windowsLoader) ComputeM0Resolution(in M0ResolutionInput) (float64, error) {
	if l.procM0Resolution == nil {
		return 0, newError(ErrCodeNotLoaded, "gc_m0_compute_resolution proc is not initialized", nil)
	}
	var out float64
	r1, _, _ := l.procM0Resolution.Call(
		uintptr(unsafe.Pointer(&in)),
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(&in)
	runtime.KeepAlive(&out)

	rc := int32(r1)
	if rc != cOK {
		return 0, mapReturnCode("gc_m0_compute_resolution", rc)
	}
	return out, nil
}

func (l *windowsLoader) M1RequiredPoints(cfg M1Config) (int, error) {
	if l.procM1ReqPoints == nil {
		return 0, newError(ErrCodeNotLoaded, "gc_m1_required_points proc is not initialized", nil)
	}
	var n uintptr
	r1, _, _ := l.procM1ReqPoints.Call(
		uintptr(unsafe.Pointer(&cfg)),
		uintptr(unsafe.Pointer(&n)),
	)
	runtime.KeepAlive(&cfg)
	runtime.KeepAlive(&n)

	rc := int32(r1)
	if rc != cOK {
		return 0, mapReturnCode("gc_m1_required_points", rc)
	}
	return int(n), nil
}

func (l *windowsLoader) GenerateM1Chromatogram(cfg M1Config, peaks []M1PeakInput, outTimeS, outSignal []float64, outMetrics []M1PeakMetrics) error {
	if l.procM1Generate == nil {
		return newError(ErrCodeNotLoaded, "gc_m1_generate_chromatogram proc is not initialized", nil)
	}
	if len(peaks) == 0 || len(outTimeS) == 0 || len(outSignal) == 0 {
		return newError(ErrCodeZeroLength, "peaks and output arrays must be non-empty", nil)
	}
	var metricsPtr uintptr
	if len(outMetrics) > 0 {
		metricsPtr = uintptr(unsafe.Pointer(&outMetrics[0]))
	}
	r1, _, _ := l.procM1Generate.Call(
		uintptr(unsafe.Pointer(&cfg)),
		uintptr(unsafe.Pointer(&peaks[0])),
		uintptr(len(peaks)),
		uintptr(unsafe.Pointer(&outTimeS[0])),
		uintptr(unsafe.Pointer(&outSignal[0])),
		uintptr(len(outTimeS)),
		metricsPtr,
	)
	runtime.KeepAlive(&cfg)
	runtime.KeepAlive(peaks)
	runtime.KeepAlive(outTimeS)
	runtime.KeepAlive(outSignal)
	runtime.KeepAlive(outMetrics)

	rc := int32(r1)
	if rc != cOK {
		return mapReturnCode("gc_m1_generate_chromatogram", rc)
	}
	return nil
}

func (l *windowsLoader) IntegrateTrapezoid(timeS, signal []float64) (float64, error) {
	if l.procM1Integrate == nil {
		return 0, newError(ErrCodeNotLoaded, "gc_m1_integrate_trapezoid proc is not initialized", nil)
	}
	if len(timeS) < 2 || len(signal) != len(timeS) {
		return 0, newError(ErrCodeOutOfRange, "time_s and signal must have matching length >= 2", nil)
	}
	var out float64
	r1, _, _ := l.procM1Integrate.Call(
		uintptr(unsafe.Pointer(&timeS[0])),
		uintptr(unsafe.Pointer(&signal[0])),
		uintptr(len(timeS)),
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(timeS)
	runtime.KeepAlive(signal)
	runtime.KeepAlive(&out)

	rc := int32(r1)
	if rc != cOK {
		return 0, mapReturnCode("gc_m1_integrate_trapezoid", rc)
	}
	return out, nil
}

func (l *windowsLoader) ApplyM2TCD(cfg M2TcdConfig, timeS, moleFractionMolMol, outResponseMolMol []float64) (M2DetectorStats, error) {
	if l.procM2TCD == nil {
		return M2DetectorStats{}, newError(ErrCodeNotLoaded, "gc_m2_apply_tcd proc is not initialized", nil)
	}
	var stats M2DetectorStats
	r1, _, _ := l.procM2TCD.Call(
		uintptr(unsafe.Pointer(&cfg)),
		uintptr(unsafe.Pointer(&timeS[0])),
		uintptr(unsafe.Pointer(&moleFractionMolMol[0])),
		uintptr(len(timeS)),
		uintptr(unsafe.Pointer(&outResponseMolMol[0])),
		uintptr(unsafe.Pointer(&stats)),
	)
	runtime.KeepAlive(&cfg)
	runtime.KeepAlive(timeS)
	runtime.KeepAlive(moleFractionMolMol)
	runtime.KeepAlive(outResponseMolMol)
	runtime.KeepAlive(&stats)

	rc := int32(r1)
	if rc != cOK {
		return M2DetectorStats{}, mapReturnCode("gc_m2_apply_tcd", rc)
	}
	return stats, nil
}

func (l *windowsLoader) ApplyM2FID(cfg M2FidConfig, timeS, massFractionKgKg, outResponseKgS []float64) (M2DetectorStats, error) {
	if l.procM2FID == nil {
		return M2DetectorStats{}, newError(ErrCodeNotLoaded, "gc_m2_apply_fid proc is not initialized", nil)
	}
	var stats M2DetectorStats
	r1, _, _ := l.procM2FID.Call(
		uintptr(unsafe.Pointer(&cfg)),
		uintptr(unsafe.Pointer(&timeS[0])),
		uintptr(unsafe.Pointer(&massFractionKgKg[0])),
		uintptr(len(timeS)),
		uintptr(unsafe.Pointer(&outResponseKgS[0])),
		uintptr(unsafe.Pointer(&stats)),
	)
	runtime.KeepAlive(&cfg)
	runtime.KeepAlive(timeS)
	runtime.KeepAlive(massFractionKgKg)
	runtime.KeepAlive(outResponseKgS)
	runtime.KeepAlive(&stats)

	rc := int32(r1)
	if rc != cOK {
		return M2DetectorStats{}, mapReturnCode("gc_m2_apply_fid", rc)
	}
	return stats, nil
}

func mapReturnCode(fn string, rc int32) *EngineError {
	switch rc {
	case cErrNullPtr:
		return newError(ErrCodeNullPointer, fmt.Sprintf("%s received null pointer", fn), nil)
	case cErrInvalidNum:
		return newError(ErrCodeInvalidInput, fmt.Sprintf("%s rejected non-finite (NaN/Inf) value", fn), nil)
	case cErrZeroLength:
		return newError(ErrCodeZeroLength, fmt.Sprintf("%s rejected zero or insufficient length", fn), nil)
	case cErrOutOfRange:
		return newError(ErrCodeOutOfRange, fmt.Sprintf("%s rejected out-of-range parameter", fn), nil)
	case cErrCoarseSample:
		return newError(ErrCodeCoarseSample, fmt.Sprintf("%s rejected coarse sample_interval_s (dt > sigma/5)", fn), nil)
	default:
		return newError(ErrCodeCallFailed, fmt.Sprintf("%s returned error code %d", fn, rc), nil)
	}
}
