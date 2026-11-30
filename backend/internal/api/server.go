package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/columnlib"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/database"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/experiment"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
)

// EngineProvider abstracts the engine client for HTTP handlers and unit tests.
type EngineProvider interface {
	Version() (string, error)
	Status() engineclient.Status
}

// ExperimentService abstracts experiment business operations for HTTP handlers.
type ExperimentService interface {
	Create(ctx context.Context, in experiment.CreateInput) (experiment.Experiment, error)
	GetByID(ctx context.Context, id string) (experiment.Experiment, error)
	List(ctx context.Context, limit, offset int) ([]experiment.Experiment, error)
}

// SimulationService abstracts simulation preview, run, and lookup operations.
type SimulationService interface {
	Preview(ctx context.Context, in simulation.SimulationInput) (simulation.SimulationResult, error)
	Run(ctx context.Context, req simulation.RunRequest) (database.SimulationRun, simulation.SimulationResult, error)
	GetRun(ctx context.Context, id string) (database.SimulationRun, error)
}

// ColumnService abstracts column library listing and hard-constraint filtering.
type ColumnService interface {
	ListColumns(ctx context.Context) ([]columnlib.ColumnRecord, error)
	FilterColumns(ctx context.Context, req columnlib.FilterRequest) (columnlib.FilterResult, error)
}

// ServerOptions configures optional router dependencies.
type ServerOptions struct {
	Experiments   ExperimentService
	Simulation    SimulationService
	Columns       ColumnService
	FrontendDir   string
	ShutdownToken string
	OnShutdown    func()
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type apiResponse struct {
	RequestID string    `json:"request_id"`
	OK        bool      `json:"ok"`
	Data      any       `json:"data,omitempty"`
	Error     *apiError `json:"error,omitempty"`
}

// NewRouter constructs the /api/v1 HTTP handler with unified error handling and request_id.
func NewRouter(appVersion string, engine EngineProvider, opts ...ServerOptions) http.Handler {
	var opt ServerOptions
	if len(opts) > 0 {
		opt = opts[0]
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodGet {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
			return
		}
		writeOK(w, reqID, map[string]any{
			"status":      "ok",
			"app_version": appVersion,
		})
	})

	mux.HandleFunc("/api/v1/engine/version", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodGet {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
			return
		}
		if engine == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, engineclient.ErrCodeNotLoaded, "engine client is not configured")
			return
		}
		ver, err := engine.Version()
		if err != nil {
			code, status := mapEngineError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeOK(w, reqID, map[string]any{
			"engine_version": ver,
		})
	})

	mux.HandleFunc("/api/v1/engine/status", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodGet {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
			return
		}
		if engine == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, engineclient.ErrCodeNotLoaded, "engine client is not configured")
			return
		}
		writeOK(w, reqID, engine.Status())
	})

	mux.HandleFunc("/api/v1/experiments", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Experiments == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "EXPERIMENTS_UNAVAILABLE", "experiment service is not configured")
			return
		}
		switch r.Method {
		case http.MethodGet:
			limit := parseIntQuery(r, "limit", 50)
			offset := parseIntQuery(r, "offset", 0)
			items, err := opt.Experiments.List(r.Context(), limit, offset)
			if err != nil {
				writeError(w, reqID, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
				return
			}
			writeOK(w, reqID, map[string]any{
				"items":  items,
				"count":  len(items),
				"limit":  limit,
				"offset": offset,
			})
		case http.MethodPost:
			var in experiment.CreateInput
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
			if err := dec.Decode(&in); err != nil {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
				return
			}
			created, err := opt.Experiments.Create(r.Context(), in)
			if err != nil {
				if errors.Is(err, experiment.ErrInvalidInput) {
					writeError(w, reqID, http.StatusBadRequest, "INVALID_INPUT", err.Error())
					return
				}
				writeError(w, reqID, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, apiResponse{
				RequestID: reqID,
				OK:        true,
				Data:      created,
			})
		default:
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET and POST are supported")
		}
	})

	mux.HandleFunc("/api/v1/experiments/", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Experiments == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "EXPERIMENTS_UNAVAILABLE", "experiment service is not configured")
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/experiments/")
		if id == "" || strings.Contains(id, "/") {
			writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
			return
		}
		if r.Method != http.MethodGet {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
			return
		}
		exp, err := opt.Experiments.GetByID(r.Context(), id)
		if err != nil {
			if errors.Is(err, experiment.ErrNotFound) {
				writeError(w, reqID, http.StatusNotFound, "EXPERIMENT_NOT_FOUND", err.Error())
				return
			}
			if errors.Is(err, experiment.ErrInvalidInput) {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_INPUT", err.Error())
				return
			}
			writeError(w, reqID, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
			return
		}
		writeOK(w, reqID, exp)
	})

	mux.HandleFunc("/api/v1/simulation/preview", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		if opt.Simulation == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "SIMULATION_UNAVAILABLE", "simulation service is not configured")
			return
		}
		var in simulation.SimulationInput
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		if err := dec.Decode(&in); err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
			return
		}
		res, err := opt.Simulation.Preview(r.Context(), in)
		if err != nil {
			code, status := mapSimulationError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeOK(w, reqID, res)
	})

	mux.HandleFunc("/api/v1/simulation/run", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		if opt.Simulation == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "SIMULATION_UNAVAILABLE", "simulation service is not configured")
			return
		}
		var req simulation.RunRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		if err := dec.Decode(&req); err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
			return
		}
		run, res, err := opt.Simulation.Run(r.Context(), req)
		if err != nil {
			code, status := mapSimulationError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, apiResponse{
			RequestID: reqID,
			OK:        true,
			Data: map[string]any{
				"run":    run,
				"result": res,
			},
		})
	})

	mux.HandleFunc("/api/v1/simulation/", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Simulation == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "SIMULATION_UNAVAILABLE", "simulation service is not configured")
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/simulation/")
		if id == "" || strings.Contains(id, "/") {
			writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
			return
		}
		if r.Method != http.MethodGet {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
			return
		}
		run, err := opt.Simulation.GetRun(r.Context(), id)
		if err != nil {
			code, status := mapSimulationError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeOK(w, reqID, run)
	})

	mux.HandleFunc("/api/v1/columns", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodGet {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
			return
		}
		if opt.Columns == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "COLUMNS_UNAVAILABLE", "column library service is not configured")
			return
		}
		items, err := opt.Columns.ListColumns(r.Context())
		if err != nil {
			writeError(w, reqID, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
			return
		}
		writeOK(w, reqID, map[string]any{
			"items": items,
			"count": len(items),
		})
	})

	mux.HandleFunc("/api/v1/columns/filter", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		if opt.Columns == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "COLUMNS_UNAVAILABLE", "column library service is not configured")
			return
		}
		var req columnlib.FilterRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if err := dec.Decode(&req); err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
			return
		}
		res, err := opt.Columns.FilterColumns(r.Context(), req)
		if err != nil {
			if errors.Is(err, columnlib.ErrInvalidFilter) {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_INPUT", err.Error())
				return
			}
			writeError(w, reqID, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
			return
		}
		writeOK(w, reqID, res)
	})

	mux.HandleFunc("/api/v1/internal/shutdown", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		if opt.ShutdownToken == "" || opt.OnShutdown == nil {
			writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
			return
		}
		provided := r.Header.Get("X-Shutdown-Token")
		if subtle.ConstantTimeCompare([]byte(provided), []byte(opt.ShutdownToken)) != 1 {
			writeError(w, reqID, http.StatusUnauthorized, "UNAUTHORIZED", "invalid shutdown token")
			return
		}
		writeOK(w, reqID, map[string]any{"status": "shutting_down"})
		go opt.OnShutdown()
	})

	var fileServer http.Handler
	if opt.FrontendDir != "" {
		fileServer = http.FileServer(http.Dir(opt.FrontendDir))
	}

	// Catch-all: unknown /api/* routes always return unified JSON 404;
	// non-/api/* routes serve offline frontend dist when configured.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if strings.HasPrefix(r.URL.Path, "/api/") || fileServer == nil {
			writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
			return
		}
		rel := strings.TrimPrefix(filepath.Clean(r.URL.Path), string(filepath.Separator))
		if rel == "" || rel == "." {
			http.ServeFile(w, r, filepath.Join(opt.FrontendDir, "index.html"))
			return
		}
		candidate := filepath.Join(opt.FrontendDir, rel)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(opt.FrontendDir, "index.html"))
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if reqID == "" {
			reqID = generateRequestID()
		}
		r.Header.Set("X-Request-Id", reqID)
		w.Header().Set("X-Request-Id", reqID)
		mux.ServeHTTP(w, r)
	})
}

func parseIntQuery(r *http.Request, key string, fallback int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func mapSimulationError(err error) (string, int) {
	if errors.Is(err, simulation.ErrInvalidInput) {
		return "INVALID_INPUT", http.StatusBadRequest
	}
	if errors.Is(err, simulation.ErrNotFound) {
		return "SIMULATION_NOT_FOUND", http.StatusNotFound
	}
	if errors.Is(err, experiment.ErrNotFound) {
		return "EXPERIMENT_NOT_FOUND", http.StatusNotFound
	}
	var engErr *engineclient.EngineError
	if errors.As(err, &engErr) {
		return mapEngineError(err)
	}
	return "SIMULATION_FAILED", http.StatusInternalServerError
}

func mapEngineError(err error) (string, int) {
	var engErr *engineclient.EngineError
	if errors.As(err, &engErr) {
		switch engErr.Code {
		case engineclient.ErrCodeUnsupportedOS:
			return engErr.Code, http.StatusNotImplemented
		case engineclient.ErrCodeNotLoaded, engineclient.ErrCodeLoadFailed, engineclient.ErrCodeSymbolMissing:
			return engErr.Code, http.StatusServiceUnavailable
		case engineclient.ErrCodeInvalidInput, engineclient.ErrCodeOutOfRange, engineclient.ErrCodeCoarseSample:
			return engErr.Code, http.StatusBadRequest
		default:
			return engErr.Code, http.StatusInternalServerError
		}
	}
	return engineclient.ErrCodeCallFailed, http.StatusInternalServerError
}

func writeOK(w http.ResponseWriter, reqID string, data any) {
	writeJSON(w, http.StatusOK, apiResponse{
		RequestID: reqID,
		OK:        true,
		Data:      data,
	})
}

func writeError(w http.ResponseWriter, reqID string, status int, code, message string) {
	writeJSON(w, status, apiResponse{
		RequestID: reqID,
		OK:        false,
		Error: &apiError{
			Code:    code,
			Message: message,
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, payload apiResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func requestIDFrom(r *http.Request) string {
	return r.Header.Get("X-Request-Id")
}

func generateRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "req-fallback"
	}
	return "req-" + hex.EncodeToString(b[:])
}
