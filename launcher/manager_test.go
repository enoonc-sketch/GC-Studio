package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestHelperBackendProcess acts as a lightweight mock backend when invoked by Manager tests.
func TestHelperBackendProcess(t *testing.T) {
	if os.Getenv("GCSTUDIO_TEST_HELPER") != "1" {
		return
	}
	addr := os.Getenv("GCSTUDIO_ADDR")
	token := os.Getenv("GCSTUDIO_SHUTDOWN_TOKEN")

	mux := http.NewServeMux()
	srv := &http.Server{Handler: mux}

	mux.HandleFunc("/api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/api/v1/internal/shutdown", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Shutdown-Token") != token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = srv.Shutdown(ctx)
		}()
	})

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		os.Exit(2)
	}
	_ = srv.Serve(ln)
	os.Exit(0)
}

func reserveFreeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to reserve free port: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func TestManagerPortInUseReportsExplicitError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()

	mgr := NewManager(Options{
		BackendBin: os.Args[0],
		Addr:       ln.Addr().String(),
		StatePath:  filepath.Join(t.TempDir(), "state.json"),
	})

	_, startErr := mgr.Start(context.Background())
	if !errors.Is(startErr, ErrPortInUse) {
		t.Fatalf("expected ErrPortInUse, got %v", startErr)
	}
}

func TestManagerRepeatedStartStopNoOrphan(t *testing.T) {
	t.Setenv("GCSTUDIO_TEST_HELPER", "1")
	addr := reserveFreeAddr(t)
	statePath := filepath.Join(t.TempDir(), "launcher.state.json")

	mgr := NewManager(Options{
		BackendBin: os.Args[0],
		ExtraArgs:  []string{"-test.run=TestHelperBackendProcess"},
		Addr:       addr,
		StatePath:  statePath,
		StartWait:  5 * time.Second,
		StopWait:   5 * time.Second,
	})

	ctx := context.Background()

	// Run two full start/stop cycles to confirm repeatability and no port/process leak.
	for cycle := 1; cycle <= 2; cycle++ {
		st, err := mgr.Start(ctx)
		if err != nil {
			t.Fatalf("cycle %d: Start failed: %v", cycle, err)
		}
		if st.PID <= 0 {
			t.Fatalf("cycle %d: invalid PID %d", cycle, st.PID)
		}

		// Duplicate start must be rejected with ErrAlreadyRunning.
		if _, err := mgr.Start(ctx); !errors.Is(err, ErrAlreadyRunning) {
			t.Fatalf("cycle %d: expected ErrAlreadyRunning, got %v", cycle, err)
		}

		if err := mgr.Stop(ctx); err != nil {
			t.Fatalf("cycle %d: Stop failed: %v", cycle, err)
		}

		// Verify port is released after Stop.
		if err := checkPortAvailable(addr); err != nil {
			t.Fatalf("cycle %d: port %s still occupied after Stop: %v", cycle, addr, err)
		}

		// Duplicate stop returns ErrNotRunning cleanly.
		if err := mgr.Stop(ctx); !errors.Is(err, ErrNotRunning) {
			t.Fatalf("cycle %d: expected ErrNotRunning on second Stop, got %v", cycle, err)
		}
	}
}
