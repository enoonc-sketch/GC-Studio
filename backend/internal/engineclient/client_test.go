package engineclient

import (
	"errors"
	"math"
	"testing"
)

func TestClientInitialState(t *testing.T) {
	c := New("nonexistent_gc_engine.dll")
	if c.IsInitialized() {
		t.Fatalf("expected unloaded client to report IsInitialized() == false")
	}

	if _, err := c.Version(); err == nil {
		t.Fatalf("expected error from Version() when engine is not loaded")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeNotLoaded {
			t.Fatalf("expected %s, got %v", ErrCodeNotLoaded, err)
		}
	}
}

func TestClientLoadFailureReturnsStructuredCode(t *testing.T) {
	c := New("")
	err := c.Load()
	if err == nil {
		t.Fatalf("expected error when loading empty library path")
	}
	var engErr *EngineError
	if !errors.As(err, &engErr) || engErr.Code != ErrCodeLoadFailed {
		t.Fatalf("expected %s, got %v", ErrCodeLoadFailed, err)
	}

	st := c.Status()
	if st.Loaded {
		t.Fatalf("expected Status.Loaded == false")
	}
	if st.LastErrCode != ErrCodeLoadFailed {
		t.Fatalf("expected Status.LastErrCode == %s, got %s", ErrCodeLoadFailed, st.LastErrCode)
	}
}

func TestClientRejectsNonFiniteInput(t *testing.T) {
	c := New("gc_engine.dll")
	if _, err := c.AddScalar(math.NaN(), 1.0); err == nil {
		t.Fatalf("expected error for NaN input")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeInvalidInput {
			t.Fatalf("expected %s, got %v", ErrCodeInvalidInput, err)
		}
	}

	if _, err := c.AddScalar(1.0, math.Inf(1)); err == nil {
		t.Fatalf("expected error for Inf input")
	}
}
