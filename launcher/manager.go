package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

var (
	ErrAlreadyRunning = errors.New("backend is already running")
	ErrPortInUse      = errors.New("port is already in use")
	ErrNotRunning     = errors.New("backend is not running")
)

// Options configures the backend process managed by the Launcher.
type Options struct {
	BackendBin string
	ExtraArgs  []string
	Addr       string
	ConfigPath string
	StatePath  string
	StartWait  time.Duration
	StopWait   time.Duration
}

// State tracks the running backend process for clean stop and orphan prevention.
type State struct {
	PID       int    `json:"pid"`
	Addr      string `json:"addr"`
	Token     string `json:"token"`
	StartedAt string `json:"started_at"`
}

// Manager controls starting, stopping, and inspecting the GC Studio backend process.
type Manager struct {
	opts       Options
	httpClient *http.Client
}

// NewManager creates a Manager with sensible default timeouts.
func NewManager(opts Options) *Manager {
	if opts.Addr == "" {
		opts.Addr = "127.0.0.1:18080"
	}
	if opts.StatePath == "" {
		opts.StatePath = filepath.Join("data", "launcher.state.json")
	}
	if opts.StartWait <= 0 {
		opts.StartWait = 8 * time.Second
	}
	if opts.StopWait <= 0 {
		opts.StopWait = 5 * time.Second
	}
	return &Manager{
		opts: opts,
		httpClient: &http.Client{
			Timeout: 1500 * time.Millisecond,
		},
	}
}

// Start launches the backend process, checking for existing instances and port conflicts.
func (m *Manager) Start(ctx context.Context) (State, error) {
	if st, err := m.readState(); err == nil {
		if m.isHealthy(st.Addr) {
			return st, fmt.Errorf("%w (pid=%d, addr=%s)", ErrAlreadyRunning, st.PID, st.Addr)
		}
		// Clean up stale state file from a crashed or externally killed process.
		_ = os.Remove(m.opts.StatePath)
	}

	if err := checkPortAvailable(m.opts.Addr); err != nil {
		return State{}, fmt.Errorf("%w: %s (%v)", ErrPortInUse, m.opts.Addr, err)
	}

	token := generateToken()
	cmd := exec.Command(m.opts.BackendBin, m.opts.ExtraArgs...)
	env := append(os.Environ(),
		"GCSTUDIO_ADDR="+m.opts.Addr,
		"GCSTUDIO_SHUTDOWN_TOKEN="+token,
	)
	if m.opts.ConfigPath != "" {
		env = append(env, "GCSTUDIO_CONFIG="+m.opts.ConfigPath)
	}
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return State{}, fmt.Errorf("failed to start backend %q: %w", m.opts.BackendBin, err)
	}

	exitCh := make(chan error, 1)
	go func() {
		exitCh <- cmd.Wait()
	}()

	deadline := time.NewTimer(m.opts.StartWait)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			return State{}, ctx.Err()
		case waitErr := <-exitCh:
			return State{}, fmt.Errorf("backend exited prematurely during startup: %v", waitErr)
		case <-deadline.C:
			_ = cmd.Process.Kill()
			return State{}, fmt.Errorf("backend did not become healthy at %s within %s", m.opts.Addr, m.opts.StartWait)
		case <-ticker.C:
			if m.isHealthy(m.opts.Addr) {
				st := State{
					PID:       cmd.Process.Pid,
					Addr:      m.opts.Addr,
					Token:     token,
					StartedAt: time.Now().UTC().Format(time.RFC3339),
				}
				if err := m.writeState(st); err != nil {
					_ = m.requestShutdown(st)
					_ = cmd.Process.Kill()
					return State{}, err
				}
				return st, nil
			}
		}
	}
}

// Stop gracefully shuts down the managed backend and falls back to forced termination
// so no orphan process remains.
func (m *Manager) Stop(ctx context.Context) error {
	st, err := m.readState()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNotRunning
		}
		return err
	}

	// 1. Request graceful shutdown via local token-authenticated endpoint.
	_ = m.requestShutdown(st)

	// 2. Wait until port is released.
	if !m.waitPortClosed(ctx, st.Addr, m.opts.StopWait) {
		// 3. Fallback: force kill by PID.
		if proc, findErr := os.FindProcess(st.PID); findErr == nil {
			_ = proc.Kill()
		}
		m.waitPortClosed(ctx, st.Addr, 2*time.Second)
	}

	_ = os.Remove(m.opts.StatePath)
	return nil
}

// Status reports whether the managed backend is currently running and healthy.
func (m *Manager) Status() (State, bool, error) {
	st, err := m.readState()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return State{}, false, nil
		}
		return State{}, false, err
	}
	if !m.isHealthy(st.Addr) {
		return st, false, nil
	}
	return st, true, nil
}

func (m *Manager) isHealthy(addr string) bool {
	resp, err := m.httpClient.Get("http://" + addr + "/api/v1/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (m *Manager) requestShutdown(st State) error {
	req, err := http.NewRequest(http.MethodPost, "http://"+st.Addr+"/api/v1/internal/shutdown", nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Shutdown-Token", st.Token)
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func (m *Manager) waitPortClosed(ctx context.Context, addr string, timeout time.Duration) bool {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()

	for {
		if checkPortAvailable(addr) == nil {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-deadline.C:
			return checkPortAvailable(addr) == nil
		case <-ticker.C:
		}
	}
}

func (m *Manager) readState() (State, error) {
	raw, err := os.ReadFile(m.opts.StatePath)
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, fmt.Errorf("parse launcher state: %w", err)
	}
	return st, nil
}

func (m *Manager) writeState(st State) error {
	dir := filepath.Dir(m.opts.StatePath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create launcher state dir: %w", err)
		}
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(m.opts.StatePath, raw, 0o600)
}

func checkPortAvailable(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	_ = ln.Close()
	return nil
}

func generateToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("tok-%d", time.Now().UTC().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
