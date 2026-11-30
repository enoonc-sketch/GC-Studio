package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds the runtime configuration for the GC Studio backend.
type Config struct {
	Host          string `json:"host"`
	Port          int    `json:"port"`
	DataDir       string `json:"data_dir"`
	DBPath        string `json:"db_path"`
	BackupDir     string `json:"backup_dir"`
	LogDir        string `json:"log_dir"`
	LogLevel      string `json:"log_level"`
	EngineDLLPath string `json:"engine_dll_path"`
}

// Default returns the default local-only configuration (127.0.0.1 per D2).
// Relative paths are resolved against the config file directory on load.
func Default() Config {
	return Config{
		Host:          "127.0.0.1",
		Port:          18080,
		DataDir:       ".",
		DBPath:        "gcstudio.db",
		BackupDir:     "backups",
		LogDir:        "logs",
		LogLevel:      "INFO",
		EngineDLLPath: filepath.Join("build", "engine", "Release", "gc_engine.dll"),
	}
}

// Addr returns the host:port listen address.
func (c Config) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// Validate checks configuration invariants.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Host) == "" {
		return errors.New("config: host must not be empty")
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("config: port %d out of valid range 1..65535", c.Port)
	}
	if strings.TrimSpace(c.DBPath) == "" {
		return errors.New("config: db_path must not be empty")
	}
	if strings.TrimSpace(c.BackupDir) == "" {
		return errors.New("config: backup_dir must not be empty")
	}
	if strings.TrimSpace(c.LogDir) == "" {
		return errors.New("config: log_dir must not be empty")
	}
	return nil
}

// LoadOrCreate loads a JSON config file, creating one with defaults if absent,
// applies environment variable overrides, and resolves relative data paths
// against the config file's directory so paths do not drift with process cwd.
func LoadOrCreate(path string) (Config, error) {
	cfg := Default()
	baseDir := ""

	if path != "" {
		absPath, err := filepath.Abs(path)
		if err != nil {
			return Config{}, fmt.Errorf("resolve config path %q: %w", path, err)
		}
		baseDir = filepath.Dir(absPath)

		data, err := os.ReadFile(absPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				if saveErr := Save(absPath, cfg); saveErr != nil {
					return Config{}, fmt.Errorf("create default config: %w", saveErr)
				}
			} else {
				return Config{}, fmt.Errorf("read config %q: %w", absPath, err)
			}
		} else {
			if err := json.Unmarshal(data, &cfg); err != nil {
				return Config{}, fmt.Errorf("parse config %q: %w", absPath, err)
			}
			cfg = fillDefaults(cfg)
		}
	}

	if err := applyEnvOverrides(&cfg); err != nil {
		return Config{}, err
	}

	if baseDir != "" {
		cfg.DataDir = resolveRelative(baseDir, cfg.DataDir)
		cfg.DBPath = resolveRelative(baseDir, cfg.DBPath)
		cfg.BackupDir = resolveRelative(baseDir, cfg.BackupDir)
		cfg.LogDir = resolveRelative(baseDir, cfg.LogDir)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Save writes cfg as formatted JSON to path, creating parent directories if needed.
func Save(path string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create config directory %q: %w", dir, err)
		}
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("write config %q: %w", path, err)
	}
	return nil
}

func resolveRelative(baseDir, target string) string {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" || trimmed == ":memory:" || filepath.IsAbs(trimmed) {
		return trimmed
	}
	return filepath.Clean(filepath.Join(baseDir, trimmed))
}

func fillDefaults(cfg Config) Config {
	def := Default()
	if strings.TrimSpace(cfg.Host) == "" {
		cfg.Host = def.Host
	}
	if cfg.Port == 0 {
		cfg.Port = def.Port
	}
	if strings.TrimSpace(cfg.DataDir) == "" {
		cfg.DataDir = def.DataDir
	}
	if strings.TrimSpace(cfg.DBPath) == "" {
		cfg.DBPath = filepath.Join(cfg.DataDir, "gcstudio.db")
	}
	if strings.TrimSpace(cfg.BackupDir) == "" {
		cfg.BackupDir = filepath.Join(cfg.DataDir, "backups")
	}
	if strings.TrimSpace(cfg.LogDir) == "" {
		cfg.LogDir = filepath.Join(cfg.DataDir, "logs")
	}
	if strings.TrimSpace(cfg.LogLevel) == "" {
		cfg.LogLevel = def.LogLevel
	}
	if strings.TrimSpace(cfg.EngineDLLPath) == "" {
		cfg.EngineDLLPath = def.EngineDLLPath
	}
	return cfg
}

func applyEnvOverrides(cfg *Config) error {
	if addr := strings.TrimSpace(os.Getenv("GCSTUDIO_ADDR")); addr != "" {
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return fmt.Errorf("invalid GCSTUDIO_ADDR %q: %w", addr, err)
		}
		port, err := strconv.Atoi(portStr)
		if err != nil {
			return fmt.Errorf("invalid port in GCSTUDIO_ADDR %q: %w", addr, err)
		}
		cfg.Host = host
		cfg.Port = port
	}
	if dataDir := strings.TrimSpace(os.Getenv("GCSTUDIO_DATA_DIR")); dataDir != "" {
		absDir, err := filepath.Abs(dataDir)
		if err != nil {
			return fmt.Errorf("resolve GCSTUDIO_DATA_DIR %q: %w", dataDir, err)
		}
		cfg.DataDir = absDir
		cfg.DBPath = filepath.Join(absDir, "gcstudio.db")
		cfg.BackupDir = filepath.Join(absDir, "backups")
		cfg.LogDir = filepath.Join(absDir, "logs")
	}
	if dbPath := strings.TrimSpace(os.Getenv("GCSTUDIO_DB_PATH")); dbPath != "" {
		cfg.DBPath = dbPath
	}
	if logLevel := strings.TrimSpace(os.Getenv("GCSTUDIO_LOG_LEVEL")); logLevel != "" {
		cfg.LogLevel = logLevel
	}
	if dllPath := strings.TrimSpace(os.Getenv("GCSTUDIO_ENGINE_DLL")); dllPath != "" {
		cfg.EngineDLLPath = dllPath
	}
	return nil
}
