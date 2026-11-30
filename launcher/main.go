package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func exeBaseDir() string {
	exePath, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exePath)
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)

	baseDir := exeBaseDir()
	defaultBin := filepath.Join("build", "backend", "gcstudio")
	if runtime.GOOS == "windows" {
		defaultBin += ".exe"
	}

	binPath := fs.String("bin", defaultBin, "path to gcstudio backend binary")
	addr := fs.String("addr", "127.0.0.1:18080", "backend listen address")
	cfgPath := fs.String("config", filepath.Join(baseDir, "data", "config.json"), "backend config file path")
	statePath := fs.String("state", filepath.Join(baseDir, "data", "launcher.state.json"), "launcher state file path")
	_ = fs.Parse(os.Args[2:])

	mgr := NewManager(Options{
		BackendBin: *binPath,
		Addr:       *addr,
		ConfigPath: *cfgPath,
		StatePath:  *statePath,
	})

	ctx := context.Background()
	switch cmd {
	case "start":
		st, err := mgr.Start(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "start failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("GC Studio backend started (pid=%d, addr=%s)\n", st.PID, st.Addr)
	case "stop":
		if err := mgr.Stop(ctx); err != nil {
			if errors.Is(err, ErrNotRunning) {
				fmt.Println("GC Studio backend is not running")
				return
			}
			fmt.Fprintf(os.Stderr, "stop failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("GC Studio backend stopped cleanly")
	case "status":
		st, running, err := mgr.Status()
		if err != nil {
			fmt.Fprintf(os.Stderr, "status failed: %v\n", err)
			os.Exit(1)
		}
		if !running {
			fmt.Println("status: stopped")
			return
		}
		fmt.Printf("status: running (pid=%d, addr=%s, started_at=%s)\n", st.PID, st.Addr, st.StartedAt)
	case "restart":
		_ = mgr.Stop(ctx)
		st, err := mgr.Start(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "restart failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("GC Studio backend restarted (pid=%d, addr=%s)\n", st.PID, st.Addr)
	default:
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "Usage: gcstudio-launcher <start|stop|status|restart> [-bin path] [-addr 127.0.0.1:18080] [-config path] [-state path]")
}
