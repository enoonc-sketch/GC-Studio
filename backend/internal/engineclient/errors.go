package engineclient

import "fmt"

const (
	ErrCodeNotLoaded     = "ENGINE_NOT_LOADED"
	ErrCodeLoadFailed    = "ENGINE_LOAD_FAILED"
	ErrCodeSymbolMissing = "ENGINE_SYMBOL_MISSING"
	ErrCodeCallFailed    = "ENGINE_CALL_FAILED"
	ErrCodeInvalidInput  = "ENGINE_INVALID_INPUT"
	ErrCodeOutOfRange    = "ENGINE_OUT_OF_RANGE"
	ErrCodeZeroLength    = "ENGINE_ZERO_LENGTH"
	ErrCodeNullPointer   = "ENGINE_NULL_POINTER"
	ErrCodeUnsupportedOS = "ENGINE_UNSUPPORTED_OS"
	ErrCodeCoarseSample  = "ENGINE_SAMPLE_INTERVAL_TOO_COARSE"
	ErrCodeMissingDs     = "ENGINE_MISSING_DS"
)

// EngineError represents a structured error returned by the engine client.
type EngineError struct {
	Code    string
	Message string
	Cause   error
}

func (e *EngineError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s (%v)", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *EngineError) Unwrap() error {
	return e.Cause
}

func newError(code, message string, cause error) *EngineError {
	return &EngineError{
		Code:    code,
		Message: message,
		Cause:   cause,
	}
}
