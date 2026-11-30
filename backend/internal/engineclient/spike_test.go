package engineclient

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

const spikeArrayLen = 100_000

func TestProcessArrayValidation(t *testing.T) {
	c := New("nonexistent_gc_engine.dll")

	if err := c.ProcessArray(nil, nil); err == nil {
		t.Fatalf("expected error for empty input slice")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeZeroLength {
			t.Fatalf("expected %s, got %v", ErrCodeZeroLength, err)
		}
	}

	in := []float64{1, 2, 3}
	out := make([]float64, 2)
	if err := c.ProcessArray(in, out); err == nil {
		t.Fatalf("expected error for mismatched buffer lengths")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeInvalidInput {
			t.Fatalf("expected %s, got %v", ErrCodeInvalidInput, err)
		}
	}

	outOK := make([]float64, 3)
	if err := c.ProcessArray(in, outOK); err == nil {
		t.Fatalf("expected error when engine is not loaded")
	} else {
		var engErr *EngineError
		if !errors.As(err, &engErr) || engErr.Code != ErrCodeNotLoaded {
			t.Fatalf("expected %s, got %v", ErrCodeNotLoaded, err)
		}
	}
}

func resolveTestDLLPath() string {
	if p := os.Getenv("GCSTUDIO_ENGINE_DLL"); p != "" {
		return p
	}
	candidates := []string{
		filepath.Join("..", "..", "..", "build", "engine", "Release", "gc_engine.dll"),
		filepath.Join("..", "..", "..", "build", "engine", "gc_engine.dll"),
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func TestLargeArraySpike100k(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows LazyDLL 100k-point spike requires GOOS=windows; run gc_engine_spike_test on Linux or verify on Windows")
	}

	dllPath := resolveTestDLLPath()
	if dllPath == "" {
		t.Fatalf("gc_engine.dll not found; build engine first or set GCSTUDIO_ENGINE_DLL")
	}

	client := New(dllPath)
	if err := client.Load(); err != nil {
		t.Fatalf("Load(%q) failed: %v", dllPath, err)
	}

	in := make([]float64, spikeArrayLen)
	out := make([]float64, spikeArrayLen)
	for i := range in {
		in[i] = float64(i)*0.001 - 50.0
	}

	runtime.GC()
	var memBefore, memAfter runtime.MemStats
	runtime.ReadMemStats(&memBefore)

	start := time.Now()
	if err := client.ProcessArray(in, out); err != nil {
		t.Fatalf("ProcessArray(%d) failed: %v", spikeArrayLen, err)
	}
	elapsed := time.Since(start)

	runtime.ReadMemStats(&memAfter)

	for i := range out {
		expected := in[i]*1.5 + 0.25
		if math.Abs(out[i]-expected) > 1e-12 {
			t.Fatalf("point mismatch at index %d: got=%v expected=%v", i, out[i], expected)
		}
	}

	t.Logf(
		"B0.4 spike passed: n=%d elapsed=%s total_alloc_delta_bytes=%d buffer_bytes=%d",
		spikeArrayLen,
		elapsed,
		memAfter.TotalAlloc-memBefore.TotalAlloc,
		spikeArrayLen*8*2,
	)

	// Verify C++ rejects NaN input with structured ErrCodeInvalidInput.
	badIn := []float64{1.0, math.NaN(), 3.0}
	badOut := make([]float64, len(badIn))
	err := client.ProcessArray(badIn, badOut)
	if err == nil {
		t.Fatalf("expected error for NaN input")
	}
	var engErr *EngineError
	if !errors.As(err, &engErr) || engErr.Code != ErrCodeInvalidInput {
		t.Fatalf("expected %s for NaN input, got %v", ErrCodeInvalidInput, err)
	}
}

func BenchmarkProcessArray100k(b *testing.B) {
	if runtime.GOOS != "windows" {
		b.Skip("Windows LazyDLL benchmark requires GOOS=windows")
	}

	dllPath := resolveTestDLLPath()
	if dllPath == "" {
		b.Fatalf("gc_engine.dll not found; build engine first or set GCSTUDIO_ENGINE_DLL")
	}

	client := New(dllPath)
	if err := client.Load(); err != nil {
		b.Fatalf("Load(%q) failed: %v", dllPath, err)
	}

	in := make([]float64, spikeArrayLen)
	out := make([]float64, spikeArrayLen)
	for i := range in {
		in[i] = float64(i)*0.001 - 50.0
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := client.ProcessArray(in, out); err != nil {
			b.Fatalf("ProcessArray failed: %v", err)
		}
	}
}
