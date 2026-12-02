package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/api"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/chromatogram"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/columnlib"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/comms"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/compare"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/config"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/database"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/diagnosis"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/experiment"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/instrument"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/logging"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/opcua"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/report"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/teaching"
)

const appVersion = "0.1.0"

func exeDir() string {
	exePath, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exePath)
}

func defaultConfigPath() string {
	return filepath.Join(exeDir(), "data", "config.json")
}

func resolveEngineDLLPath(configured string) string {
	if configured != "" {
		if _, err := os.Stat(configured); err == nil {
			return configured
		}
	}
	colocated := filepath.Join(exeDir(), "gc_engine.dll")
	if _, err := os.Stat(colocated); err == nil {
		return colocated
	}
	return configured
}

func resolveFrontendDir() string {
	if envDir := os.Getenv("GCSTUDIO_FRONTEND_DIR"); envDir != "" {
		if info, err := os.Stat(envDir); err == nil && info.IsDir() {
			return envDir
		}
	}
	colocated := filepath.Join(exeDir(), "frontend", "dist")
	if info, err := os.Stat(colocated); err == nil && info.IsDir() {
		return colocated
	}
	return ""
}

func main() {
	cfgPath := os.Getenv("GCSTUDIO_CONFIG")
	if cfgPath == "" {
		cfgPath = defaultConfigPath()
	}

	cfg, err := config.LoadOrCreate(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	logger, err := logging.New(cfg.LogDir, cfg.LogLevel)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Close()

	db, err := database.Open(cfg.DBPath)
	if err != nil {
		logger.Errorf("failed to open database %q: %v", cfg.DBPath, err)
		os.Exit(1)
	}
	defer db.Close()

	ctx := context.Background()
	migReport, err := db.Migrate(ctx, cfg.BackupDir)
	if err != nil {
		logger.Errorf("database migration failed: %v", err)
		os.Exit(1)
	}
	if len(migReport.AppliedVersions) > 0 {
		logger.Infof("applied database migrations: %v (pre-upgrade backup: %q)", migReport.AppliedVersions, migReport.BackupPath)
	}

	if err := db.EnsureDefaultConfig(ctx, map[string]string{
		"app_version": appVersion,
		"unit_system": "SI",
	}); err != nil {
		logger.Errorf("failed to seed default system_config: %v", err)
		os.Exit(1)
	}

	dllPath := resolveEngineDLLPath(cfg.EngineDLLPath)
	ec := engineclient.New(dllPath)
	if err := ec.Load(); err != nil {
		logger.Warnf("engine failed to load at startup: %v", err)
	} else {
		ver, _ := ec.Version()
		logger.Infof("engine loaded successfully: version=%s", ver)
	}

	expRepo := database.NewExperimentRepo(db)
	expSvc := experiment.NewService(expRepo)
	runRepo := database.NewSimulationRunRepo(db)
	simSvc := simulation.NewService(ec, runRepo, expRepo)
	colSvc := columnlib.NewService(database.NewColumnRepo(db))
	cmpSvc := compare.NewService(ec, simSvc, colSvc, expRepo)
	chromSvc := chromatogram.NewService(chromatogram.NewSQLiteRepository(db.SQLDB()))
	instSvc := instrument.NewService(instrument.NewSQLiteRepository(db.SQLDB()), simSvc, colSvc)
	if nRec, recErr := instSvc.RecoverInterruptedRuns(ctx); recErr != nil {
		logger.Warnf("failed to recover interrupted instrument runs: %v", recErr)
	} else if nRec > 0 {
		logger.Infof("recovered %d interrupted instrument run(s) as ABORTED", nRec)
	}
	commsSvc := comms.NewService()
	opcuaSvc := opcua.NewService()
	diagSvc := diagnosis.NewService(diagnosis.NewSQLiteRepository(db.SQLDB()), chromSvc, instSvc)
	reportSvc := report.NewService(report.NewSQLiteRepository(db.SQLDB()), appVersion, chromSvc, instSvc, diagSvc, expSvc, simSvc)
	teachSvc := teaching.NewService(teaching.NewSQLiteRepository(db.SQLDB()))

	shutdownCh := make(chan struct{}, 1)
	triggerShutdown := func() {
		select {
		case shutdownCh <- struct{}{}:
		default:
		}
	}

	router := api.NewRouter(appVersion, ec, api.ServerOptions{
		Experiments:   expSvc,
		Simulation:    simSvc,
		Columns:       colSvc,
		Compare:       cmpSvc,
		Chromatograms: chromSvc,
		Instrument:    instSvc,
		Comms:         commsSvc,
		OPCUA:         opcuaSvc,
		Diagnosis:     diagSvc,
		Reports:       reportSvc,
		Teaching:      teachSvc,
		FrontendDir:   resolveFrontendDir(),
		ShutdownToken: os.Getenv("GCSTUDIO_SHUTDOWN_TOKEN"),
		OnShutdown:    triggerShutdown,
	})

	addr := cfg.Addr()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		logger.Errorf("cannot bind %s (port may already be in use): %v", addr, err)
		os.Exit(1)
	}

	srv := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	errCh := make(chan error, 1)
	go func() {
		logger.Infof("GC Studio backend v%s listening on http://%s", appVersion, addr)
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	select {
	case sig := <-sigCh:
		logger.Infof("received signal %s, shutting down gracefully", sig)
	case <-shutdownCh:
		logger.Infof("received internal shutdown request, shutting down gracefully")
	case serveErr := <-errCh:
		if serveErr != nil {
			logger.Errorf("server error: %v", serveErr)
			os.Exit(1)
		}
		return
	}

	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		logger.Errorf("graceful shutdown error: %v", err)
	}
	logger.Infof("GC Studio backend stopped cleanly")
}
