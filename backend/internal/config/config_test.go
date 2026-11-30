package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrCreateAndReload(t *testing.T) {
	tmp := t.TempDir()
	cfgDir := filepath.Join(tmp, "conf")
	cfgPath := filepath.Join(cfgDir, "gcstudio.json")

	cfg, err := LoadOrCreate(cfgPath)
	if err != nil {
		t.Fatalf("LoadOrCreate failed: %v", err)
	}
	if cfg.Host != "127.0.0.1" || cfg.Port != 18080 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	expectedDB := filepath.Join(cfgDir, "gcstudio.db")
	if cfg.DBPath != expectedDB {
		t.Fatalf("expected DBPath anchored to config dir %q, got %q", expectedDB, cfg.DBPath)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("expected config file to be created: %v", err)
	}

	cfg.Port = 19090
	cfg.LogLevel = "DEBUG"
	if err := Save(cfgPath, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := LoadOrCreate(cfgPath)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if reloaded.Port != 19090 || reloaded.LogLevel != "DEBUG" {
		t.Fatalf("unexpected reloaded config: %+v", reloaded)
	}
}

func TestRelativePathsDoNotDriftWithCWD(t *testing.T) {
	tmp := t.TempDir()
	cfgDir := filepath.Join(tmp, "install_data")
	cfgPath := filepath.Join(cfgDir, "config.json")
	otherDir := filepath.Join(tmp, "somewhere_else")
	if err := os.MkdirAll(otherDir, 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}

	cfg1, err := LoadOrCreate(cfgPath)
	if err != nil {
		t.Fatalf("initial LoadOrCreate failed: %v", err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd failed: %v", err)
	}
	if err := os.Chdir(otherDir); err != nil {
		t.Fatalf("Chdir failed: %v", err)
	}
	defer func() {
		_ = os.Chdir(origWD)
	}()

	cfg2, err := LoadOrCreate(cfgPath)
	if err != nil {
		t.Fatalf("second LoadOrCreate after Chdir failed: %v", err)
	}
	if cfg1.DBPath != cfg2.DBPath || cfg1.BackupDir != cfg2.BackupDir || cfg1.LogDir != cfg2.LogDir {
		t.Fatalf("paths drifted with cwd: before=%+v after=%+v", cfg1, cfg2)
	}
}

func TestEnvOverrides(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "gcstudio.json")

	t.Setenv("GCSTUDIO_ADDR", "127.0.0.1:28080")
	t.Setenv("GCSTUDIO_LOG_LEVEL", "WARN")
	t.Setenv("GCSTUDIO_DATA_DIR", filepath.Join(tmp, "appdata"))

	cfg, err := LoadOrCreate(cfgPath)
	if err != nil {
		t.Fatalf("LoadOrCreate with env failed: %v", err)
	}
	if cfg.Addr() != "127.0.0.1:28080" {
		t.Fatalf("expected 127.0.0.1:28080, got %s", cfg.Addr())
	}
	if cfg.LogLevel != "WARN" {
		t.Fatalf("expected WARN, got %s", cfg.LogLevel)
	}
	expectedDB := filepath.Join(tmp, "appdata", "gcstudio.db")
	if cfg.DBPath != expectedDB {
		t.Fatalf("expected DBPath %s, got %s", expectedDB, cfg.DBPath)
	}
}
