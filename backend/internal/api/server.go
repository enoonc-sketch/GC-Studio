package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/chromatogram"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/columnlib"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/comms"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/compare"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/database"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/diagnosis"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/experiment"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/instrument"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/opcua"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/report"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/teaching"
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
	ProgrammedPreview(ctx context.Context, in simulation.ProgrammedPreviewInput, colChecker simulation.ColumnConstraintChecker) (simulation.ProgrammedPreviewResult, error)
	MassTransferPreview(ctx context.Context, in simulation.MassTransferPreviewInput) (simulation.MassTransferPreviewResult, error)
	KovatsInvert(ctx context.Context, in simulation.KovatsInvertInput) (simulation.KovatsInvertResult, error)
	Run(ctx context.Context, req simulation.RunRequest) (database.SimulationRun, simulation.SimulationResult, error)
	GetRun(ctx context.Context, id string) (database.SimulationRun, error)
}

// ColumnService abstracts column library listing and hard-constraint filtering.
type ColumnService interface {
	ListColumns(ctx context.Context) ([]columnlib.ColumnRecord, error)
	FilterColumns(ctx context.Context, req columnlib.FilterRequest) (columnlib.FilterResult, error)
}

// CompareService abstracts candidate column simulation comparison (pure computation, no persistence).
type CompareService interface {
	Compare(ctx context.Context, req compare.CompareRequest) (compare.CompareResult, error)
}

// ChromatogramDataService abstracts CSV import, peak analysis, simulated-vs-measured comparison, and report export.
type ChromatogramDataService interface {
	ImportCSV(ctx context.Context, filename string, data []byte) (chromatogram.ChromatogramMeta, error)
	GetChromatogram(ctx context.Context, id string) (chromatogram.ChromatogramDetail, error)
	ListChromatograms(ctx context.Context, limit, offset int) ([]chromatogram.ChromatogramMeta, error)
	AnalyzePeaks(ctx context.Context, id string) (chromatogram.PeakAnalysisResult, error)
	GetPeaks(ctx context.Context, id string) (chromatogram.PeakAnalysisResult, error)
	ComparePeaks(ctx context.Context, chromatogramID string, req chromatogram.ComparePeaksRequest) (chromatogram.PeakComparisonResult, error)
	GetComparison(ctx context.Context, comparisonID string) (chromatogram.PeakComparisonResult, error)
	ListComparisons(ctx context.Context, chromatogramID string) ([]chromatogram.PeakComparisonResult, error)
	ExportReportMarkdown(ctx context.Context, chromatogramID string) (string, error)
}

// InstrumentService abstracts P6.1 virtual GC configuration, status, and run lifecycle operations.
type InstrumentService interface {
	UpsertConfig(ctx context.Context, in instrument.VirtualInstrumentConfig) (instrument.InstrumentStatusSnapshot, error)
	GetStatus(ctx context.Context) (instrument.InstrumentStatusSnapshot, error)
	StartRun(ctx context.Context, req instrument.StartRunRequest) (instrument.StartRunResponse, error)
	StartRunAsync(ctx context.Context, req instrument.StartRunRequest) (instrument.StartRunAsyncResponse, error)
	GetRun(ctx context.Context, runID string) (instrument.RunRecord, error)
	GetRunResult(ctx context.Context, runID string) (instrument.RunResultPayload, error)
	ListRuns(ctx context.Context, limit, offset int) ([]instrument.RunRecord, error)
	AbortRun(ctx context.Context, runID string) (instrument.RunRecord, error)
}

// CommsService abstracts P7.1 Modbus TCP lab sessions.
type CommsService interface {
	CreateSession(req comms.CreateSessionRequest) (comms.SessionSummary, error)
	GetSession(id string) (comms.SessionSnapshot, error)
	WriteSession(id string, req comms.WriteRequest) (comms.WriteResponse, error)
	StartSession(id string) (comms.SessionSnapshot, error)
	AbortSession(id string) (comms.SessionSnapshot, error)
	DeleteSession(id string) error
}

// OPCUAService abstracts P7.2 OPC UA lab sessions.
type OPCUAService interface {
	CreateSession(req opcua.CreateSessionRequest) (opcua.SessionSummary, error)
	GetSession(id string) (opcua.SessionSnapshot, error)
	WriteSession(id string, req opcua.WriteRequest) (opcua.WriteResponse, error)
	StartSession(id string) (opcua.SessionSnapshot, error)
	AbortSession(id string) (opcua.SessionSnapshot, error)
	DeleteSession(id string) error
}

// DiagnosisService abstracts P8.1 rule-based fault diagnosis and seed case library.
type DiagnosisService interface {
	Analyze(ctx context.Context, req diagnosis.AnalyzeRequest) (diagnosis.DiagnosisOutput, error)
	Predict(ctx context.Context, req diagnosis.AnalyzeRequest) (diagnosis.PredictOutput, error)
	ListCases(ctx context.Context) ([]diagnosis.DiagnosisCase, error)
	GetCaseByID(ctx context.Context, id string) (diagnosis.DiagnosisCase, error)
}

// ReportService abstracts P9 unified report center generation, persistence, and download.
type ReportService interface {
	CreateReport(ctx context.Context, req report.CreateReportRequest) (report.ReportSummary, error)
	GetReport(ctx context.Context, id string) (report.ReportDetail, error)
	GetReportDownload(ctx context.Context, id, format string) (filename, contentType string, data []byte, err error)
	ListReports(ctx context.Context, limit, offset int) ([]report.ReportSummary, error)
	DeleteReport(ctx context.Context, id string) error
}

// TeachingService abstracts T1 guided lab catalog and local progress tracking.
type TeachingService interface {
	ListLabs() []teaching.Lab
	RecordProgress(ctx context.Context, req teaching.RecordProgressRequest) (teaching.ProgressRecord, error)
	ListProgress(ctx context.Context) ([]teaching.LabProgressSummary, error)
}

// ServerOptions configures optional router dependencies.
type ServerOptions struct {
	Experiments   ExperimentService
	Simulation    SimulationService
	Columns       ColumnService
	Compare       CompareService
	Chromatograms ChromatogramDataService
	Instrument    InstrumentService
	Comms         CommsService
	OPCUA         OPCUAService
	Diagnosis     DiagnosisService
	Reports       ReportService
	Teaching      TeachingService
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

	mux.HandleFunc("/api/v1/simulation/programmed-preview", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		if opt.Simulation == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "SIMULATION_UNAVAILABLE", "simulation service is not configured")
			return
		}
		var in simulation.ProgrammedPreviewInput
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		if err := dec.Decode(&in); err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
			return
		}
		res, err := opt.Simulation.ProgrammedPreview(r.Context(), in, opt.Columns)
		if err != nil {
			code, status := mapSimulationError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeOK(w, reqID, res)
	})

	mux.HandleFunc("/api/v1/simulation/mass-transfer-preview", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		if opt.Simulation == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "SIMULATION_UNAVAILABLE", "simulation service is not configured")
			return
		}
		var in simulation.MassTransferPreviewInput
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		if err := dec.Decode(&in); err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
			return
		}
		res, err := opt.Simulation.MassTransferPreview(r.Context(), in)
		if err != nil {
			code, status := mapSimulationError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeOK(w, reqID, res)
	})

	mux.HandleFunc("/api/v1/simulation/kovats-invert", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		if opt.Simulation == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "SIMULATION_UNAVAILABLE", "simulation service is not configured")
			return
		}
		var in simulation.KovatsInvertInput
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if err := dec.Decode(&in); err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
			return
		}
		res, err := opt.Simulation.KovatsInvert(r.Context(), in)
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

	mux.HandleFunc("/api/v1/columns/compare", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		if opt.Compare == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "COMPARE_UNAVAILABLE", "column comparison service is not configured")
			return
		}
		var req compare.CompareRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		if err := dec.Decode(&req); err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
			return
		}
		res, err := opt.Compare.Compare(r.Context(), req)
		if err != nil {
			if errors.Is(err, compare.ErrInvalidInput) {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_INPUT", err.Error())
				return
			}
			code, status := mapSimulationError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeOK(w, reqID, res)
	})

	// P5.1: CSV import endpoint (multipart/form-data field "file")
	mux.HandleFunc("/api/v1/data/import-csv", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		if opt.Chromatograms == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "DATA_UNAVAILABLE", "chromatogram data service is not configured")
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, chromatogram.MaxCSVFileBytes+1<<20)
		if err := r.ParseMultipartForm(chromatogram.MaxCSVFileBytes); err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_INPUT", "上传文件大小超出上限（10 MB）或表单格式无效：超限文件会导致内存与写入开销过大；正确范围：<= 10 MB 的 multipart/form-data（字段名 file）")
			return
		}
		file, hdr, err := r.FormFile("file")
		if err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_INPUT", "缺少上传文件字段 file：规范 CSV 导入需通过 multipart 表单字段 file 上传文件；正确范围：包含 file 字段的有效 multipart 上传请求")
			return
		}
		defer file.Close()

		rawBytes, err := io.ReadAll(io.LimitReader(file, chromatogram.MaxCSVFileBytes+1))
		if err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_INPUT", "读取上传文件内容失败：流读取中断会导致数据不完整；正确范围：<= 10 MB 的合法 CSV 文件")
			return
		}

		meta, err := opt.Chromatograms.ImportCSV(r.Context(), hdr.Filename, rawBytes)
		if err != nil {
			if errors.Is(err, chromatogram.ErrInvalidInput) {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_INPUT", err.Error())
				return
			}
			writeError(w, reqID, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, apiResponse{
			RequestID: reqID,
			OK:        true,
			Data:      meta,
		})
	})

	// P5.1: Chromatogram list endpoint
	mux.HandleFunc("/api/v1/data/chromatograms", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodGet {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
			return
		}
		if opt.Chromatograms == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "DATA_UNAVAILABLE", "chromatogram data service is not configured")
			return
		}
		limit := parseIntQuery(r, "limit", 50)
		offset := parseIntQuery(r, "offset", 0)
		items, err := opt.Chromatograms.ListChromatograms(r.Context(), limit, offset)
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
	})

	mux.HandleFunc("/api/v1/data/comparisons/", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if r.Method != http.MethodGet {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
			return
		}
		if opt.Chromatograms == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "DATA_UNAVAILABLE", "chromatogram data service is not configured")
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/data/comparisons/")
		if id == "" || strings.Contains(id, "/") {
			writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
			return
		}
		comp, err := opt.Chromatograms.GetComparison(r.Context(), id)
		if err != nil {
			code, status := mapChromatogramError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeOK(w, reqID, comp)
	})

	// P5.1: Chromatogram detail & peak analysis routes
	mux.HandleFunc("/api/v1/data/chromatograms/", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Chromatograms == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "DATA_UNAVAILABLE", "chromatogram data service is not configured")
			return
		}

		rest := strings.TrimPrefix(r.URL.Path, "/api/v1/data/chromatograms/")
		if rest == "" {
			writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
			return
		}

		parts := strings.Split(strings.Trim(rest, "/"), "/")
		if len(parts) == 1 {
			if r.Method != http.MethodGet {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
				return
			}
			detail, err := opt.Chromatograms.GetChromatogram(r.Context(), parts[0])
			if err != nil {
				code, status := mapChromatogramError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, detail)
			return
		}

		if len(parts) == 2 && parts[1] == "analyze" {
			if r.Method != http.MethodPost {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
				return
			}
			res, err := opt.Chromatograms.AnalyzePeaks(r.Context(), parts[0])
			if err != nil {
				code, status := mapChromatogramError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, res)
			return
		}

		if len(parts) == 2 && parts[1] == "peaks" {
			if r.Method != http.MethodGet {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
				return
			}
			res, err := opt.Chromatograms.GetPeaks(r.Context(), parts[0])
			if err != nil {
				code, status := mapChromatogramError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, res)
			return
		}

		if len(parts) == 2 && parts[1] == "compare" {
			if r.Method != http.MethodPost {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
				return
			}
			var req chromatogram.ComparePeaksRequest
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
			if err := dec.Decode(&req); err != nil {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
				return
			}
			res, err := opt.Chromatograms.ComparePeaks(r.Context(), parts[0], req)
			if err != nil {
				code, status := mapChromatogramError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, apiResponse{
				RequestID: reqID,
				OK:        true,
				Data:      res,
			})
			return
		}

		if len(parts) == 2 && parts[1] == "comparisons" {
			if r.Method != http.MethodGet {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
				return
			}
			list, err := opt.Chromatograms.ListComparisons(r.Context(), parts[0])
			if err != nil {
				code, status := mapChromatogramError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, map[string]any{
				"items": list,
				"count": len(list),
			})
			return
		}

		if len(parts) == 2 && parts[1] == "report" {
			if r.Method != http.MethodGet {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
				return
			}
			md, err := opt.Chromatograms.ExportReportMarkdown(r.Context(), parts[0])
			if err != nil {
				code, status := mapChromatogramError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s-report.md\"", parts[0]))
			w.Header().Set("X-Request-Id", reqID)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(md))
			return
		}

		writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
	})

	// P6.1: Virtual GC instrument configuration & status
	mux.HandleFunc("/api/v1/instrument", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Instrument == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "INSTRUMENT_UNAVAILABLE", "virtual instrument service is not configured")
			return
		}
		switch r.Method {
		case http.MethodGet:
			snap, err := opt.Instrument.GetStatus(r.Context())
			if err != nil {
				code, status := mapInstrumentError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, snap)
		case http.MethodPost:
			var cfg instrument.VirtualInstrumentConfig
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
			if err := dec.Decode(&cfg); err != nil {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
				return
			}
			snap, err := opt.Instrument.UpsertConfig(r.Context(), cfg)
			if err != nil {
				code, status := mapInstrumentError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, snap)
		default:
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET and POST are supported")
		}
	})

	// P6.1: Virtual GC run start & list
	mux.HandleFunc("/api/v1/instrument/runs", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Instrument == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "INSTRUMENT_UNAVAILABLE", "virtual instrument service is not configured")
			return
		}
		switch r.Method {
		case http.MethodGet:
			limit := parseIntQuery(r, "limit", 50)
			offset := parseIntQuery(r, "offset", 0)
			items, err := opt.Instrument.ListRuns(r.Context(), limit, offset)
			if err != nil {
				code, status := mapInstrumentError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, map[string]any{
				"items":  items,
				"count":  len(items),
				"limit":  limit,
				"offset": offset,
			})
		case http.MethodPost:
			var req instrument.StartRunRequest
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
			if err := dec.Decode(&req); err != nil {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
				return
			}
			res, err := opt.Instrument.StartRunAsync(r.Context(), req)
			if err != nil {
				code, status := mapInstrumentError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeJSON(w, http.StatusAccepted, apiResponse{
				RequestID: reqID,
				OK:        true,
				Data:      res,
			})
		default:
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET and POST are supported")
		}
	})

	// P6.1: Virtual GC run detail & abort
	mux.HandleFunc("/api/v1/instrument/runs/", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Instrument == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "INSTRUMENT_UNAVAILABLE", "virtual instrument service is not configured")
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/v1/instrument/runs/")
		parts := strings.Split(strings.Trim(rest, "/"), "/")
		if len(parts) == 1 && parts[0] != "" {
			if r.Method != http.MethodGet {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
				return
			}
			rec, err := opt.Instrument.GetRun(r.Context(), parts[0])
			if err != nil {
				code, status := mapInstrumentError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, rec)
			return
		}
		if len(parts) == 2 && parts[1] == "abort" {
			if r.Method != http.MethodPost {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
				return
			}
			rec, err := opt.Instrument.AbortRun(r.Context(), parts[0])
			if err != nil {
				code, status := mapInstrumentError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, rec)
			return
		}
		if len(parts) == 2 && parts[1] == "result" {
			if r.Method != http.MethodGet {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
				return
			}
			res, err := opt.Instrument.GetRunResult(r.Context(), parts[0])
			if err != nil {
				code, status := mapInstrumentError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, res)
			return
		}
		writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
	})

	// P7.1: Modbus TCP comms lab session creation
	mux.HandleFunc("/api/v1/comms/modbus/sessions", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Comms == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "COMMS_UNAVAILABLE", "comms lab service is not configured")
			return
		}
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		var req comms.CreateSessionRequest
		if r.Body != nil {
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
			if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
				return
			}
		}
		sum, err := opt.Comms.CreateSession(req)
		if err != nil {
			code, status := mapCommsError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, apiResponse{
			RequestID: reqID,
			OK:        true,
			Data:      sum,
		})
	})

	// P7.1: Modbus TCP comms lab session detail, write, start, abort, delete
	mux.HandleFunc("/api/v1/comms/modbus/sessions/", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Comms == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "COMMS_UNAVAILABLE", "comms lab service is not configured")
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/v1/comms/modbus/sessions/")
		parts := strings.Split(strings.Trim(rest, "/"), "/")
		if len(parts) == 1 && parts[0] != "" {
			switch r.Method {
			case http.MethodGet:
				snap, err := opt.Comms.GetSession(parts[0])
				if err != nil {
					code, status := mapCommsError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, snap)
			case http.MethodDelete:
				if err := opt.Comms.DeleteSession(parts[0]); err != nil {
					code, status := mapCommsError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, map[string]any{"deleted": true, "id": parts[0]})
			default:
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET and DELETE are supported")
			}
			return
		}
		if len(parts) == 2 && parts[0] != "" {
			if r.Method != http.MethodPost {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
				return
			}
			switch parts[1] {
			case "write":
				var req comms.WriteRequest
				dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
				if err := dec.Decode(&req); err != nil {
					writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
					return
				}
				res, err := opt.Comms.WriteSession(parts[0], req)
				if err != nil {
					code, status := mapCommsError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, res)
				return
			case "start":
				snap, err := opt.Comms.StartSession(parts[0])
				if err != nil {
					code, status := mapCommsError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, snap)
				return
			case "abort":
				snap, err := opt.Comms.AbortSession(parts[0])
				if err != nil {
					code, status := mapCommsError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, snap)
				return
			}
		}
		writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
	})

	// P7.2: OPC UA comms lab session creation
	mux.HandleFunc("/api/v1/comms/opcua/sessions", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.OPCUA == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "COMMS_UNAVAILABLE", "OPC UA lab service is not configured")
			return
		}
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		var req opcua.CreateSessionRequest
		if r.Body != nil {
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
			if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
				return
			}
		}
		sum, err := opt.OPCUA.CreateSession(req)
		if err != nil {
			code, status := mapOPCUAError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, apiResponse{
			RequestID: reqID,
			OK:        true,
			Data:      sum,
		})
	})

	// P7.2: OPC UA comms lab session detail, write, start, abort, delete
	mux.HandleFunc("/api/v1/comms/opcua/sessions/", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.OPCUA == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "COMMS_UNAVAILABLE", "OPC UA lab service is not configured")
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/v1/comms/opcua/sessions/")
		parts := strings.Split(strings.Trim(rest, "/"), "/")
		if len(parts) == 1 && parts[0] != "" {
			switch r.Method {
			case http.MethodGet:
				snap, err := opt.OPCUA.GetSession(parts[0])
				if err != nil {
					code, status := mapOPCUAError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, snap)
			case http.MethodDelete:
				if err := opt.OPCUA.DeleteSession(parts[0]); err != nil {
					code, status := mapOPCUAError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, map[string]any{"deleted": true, "id": parts[0]})
			default:
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET and DELETE are supported")
			}
			return
		}
		if len(parts) == 2 && parts[0] != "" {
			if r.Method != http.MethodPost {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
				return
			}
			switch parts[1] {
			case "write":
				var req opcua.WriteRequest
				dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
				if err := dec.Decode(&req); err != nil {
					writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
					return
				}
				res, err := opt.OPCUA.WriteSession(parts[0], req)
				if err != nil {
					code, status := mapOPCUAError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, res)
				return
			case "start":
				snap, err := opt.OPCUA.StartSession(parts[0])
				if err != nil {
					code, status := mapOPCUAError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, snap)
				return
			case "abort":
				snap, err := opt.OPCUA.AbortSession(parts[0])
				if err != nil {
					code, status := mapOPCUAError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, snap)
				return
			}
		}
		writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
	})

	// P8.1: Rule-based fault diagnosis analyze endpoint
	mux.HandleFunc("/api/v1/diagnosis/analyze", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Diagnosis == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "DIAGNOSIS_UNAVAILABLE", "diagnosis service is not configured")
			return
		}
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		var req diagnosis.AnalyzeRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
		if err := dec.Decode(&req); err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
			return
		}
		out, err := opt.Diagnosis.Analyze(r.Context(), req)
		if err != nil {
			code, status := mapDiagnosisError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeOK(w, reqID, out)
	})

	// P8.2: Local MLP model fault prediction endpoint
	mux.HandleFunc("/api/v1/diagnosis/predict", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Diagnosis == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "DIAGNOSIS_UNAVAILABLE", "diagnosis service is not configured")
			return
		}
		if r.Method != http.MethodPost {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only POST is supported")
			return
		}
		var req diagnosis.AnalyzeRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
		if err := dec.Decode(&req); err != nil {
			writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
			return
		}
		out, err := opt.Diagnosis.Predict(r.Context(), req)
		if err != nil {
			code, status := mapDiagnosisError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeOK(w, reqID, out)
	})

	// P8.1: Diagnosis case library list
	mux.HandleFunc("/api/v1/diagnosis/cases", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Diagnosis == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "DIAGNOSIS_UNAVAILABLE", "diagnosis service is not configured")
			return
		}
		if r.Method != http.MethodGet {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
			return
		}
		items, err := opt.Diagnosis.ListCases(r.Context())
		if err != nil {
			code, status := mapDiagnosisError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeOK(w, reqID, map[string]any{"items": items, "count": len(items)})
	})

	// P8.1: Diagnosis case library detail
	mux.HandleFunc("/api/v1/diagnosis/cases/", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Diagnosis == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "DIAGNOSIS_UNAVAILABLE", "diagnosis service is not configured")
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/diagnosis/cases/")
		if id == "" || strings.Contains(id, "/") {
			writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
			return
		}
		if r.Method != http.MethodGet {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
			return
		}
		c, err := opt.Diagnosis.GetCaseByID(r.Context(), id)
		if err != nil {
			code, status := mapDiagnosisError(err)
			writeError(w, reqID, status, code, err.Error())
			return
		}
		writeOK(w, reqID, c)
	})

	// P9: Unified report center (list & create)
	mux.HandleFunc("/api/v1/reports", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Reports == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "REPORTS_UNAVAILABLE", "report center service is not configured")
			return
		}
		switch r.Method {
		case http.MethodGet:
			limit := parseIntQuery(r, "limit", 50)
			offset := parseIntQuery(r, "offset", 0)
			items, err := opt.Reports.ListReports(r.Context(), limit, offset)
			if err != nil {
				code, status := mapReportError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, map[string]any{"items": items, "count": len(items)})
		case http.MethodPost:
			var req report.CreateReportRequest
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
			if err := dec.Decode(&req); err != nil {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
				return
			}
			sum, err := opt.Reports.CreateReport(r.Context(), req)
			if err != nil {
				code, status := mapReportError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, apiResponse{
				RequestID: reqID,
				OK:        true,
				Data:      sum,
			})
		default:
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET and POST are supported")
		}
	})

	// P9: Unified report center (get, delete, download)
	mux.HandleFunc("/api/v1/reports/", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Reports == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "REPORTS_UNAVAILABLE", "report center service is not configured")
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/v1/reports/")
		parts := strings.Split(strings.Trim(rest, "/"), "/")
		if len(parts) == 1 && parts[0] != "" {
			switch r.Method {
			case http.MethodGet:
				det, err := opt.Reports.GetReport(r.Context(), parts[0])
				if err != nil {
					code, status := mapReportError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, det)
			case http.MethodDelete:
				if err := opt.Reports.DeleteReport(r.Context(), parts[0]); err != nil {
					code, status := mapReportError(err)
					writeError(w, reqID, status, code, err.Error())
					return
				}
				writeOK(w, reqID, map[string]any{"deleted": true, "id": parts[0]})
			default:
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET and DELETE are supported")
			}
			return
		}
		if len(parts) == 2 && parts[0] != "" && parts[1] == "download" {
			if r.Method != http.MethodGet {
				writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
				return
			}
			format := r.URL.Query().Get("format")
			fname, ctype, data, err := opt.Reports.GetReportDownload(r.Context(), parts[0], format)
			if err != nil {
				code, status := mapReportError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			w.Header().Set("Content-Type", ctype)
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fname))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
			return
		}
		writeError(w, reqID, http.StatusNotFound, "NOT_FOUND", "route not found")
	})

	// T1: Teaching guided labs catalog
	mux.HandleFunc("/api/v1/teaching/labs", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Teaching == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "TEACHING_UNAVAILABLE", "teaching service is not configured")
			return
		}
		if r.Method != http.MethodGet {
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET is supported")
			return
		}
		labs := opt.Teaching.ListLabs()
		writeOK(w, reqID, map[string]any{"items": labs, "count": len(labs)})
	})

	// T1: Teaching progress (list & record)
	mux.HandleFunc("/api/v1/teaching/progress", func(w http.ResponseWriter, r *http.Request) {
		reqID := requestIDFrom(r)
		if opt.Teaching == nil {
			writeError(w, reqID, http.StatusServiceUnavailable, "TEACHING_UNAVAILABLE", "teaching service is not configured")
			return
		}
		switch r.Method {
		case http.MethodGet:
			items, err := opt.Teaching.ListProgress(r.Context())
			if err != nil {
				code, status := mapTeachingError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeOK(w, reqID, map[string]any{"items": items, "count": len(items)})
		case http.MethodPost:
			var req teaching.RecordProgressRequest
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
			if err := dec.Decode(&req); err != nil {
				writeError(w, reqID, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
				return
			}
			rec, err := opt.Teaching.RecordProgress(r.Context(), req)
			if err != nil {
				code, status := mapTeachingError(err)
				writeError(w, reqID, status, code, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, apiResponse{
				RequestID: reqID,
				OK:        true,
				Data:      rec,
			})
		default:
			writeError(w, reqID, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "only GET and POST are supported")
		}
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

func mapChromatogramError(err error) (string, int) {
	if errors.Is(err, chromatogram.ErrInvalidInput) {
		return "INVALID_INPUT", http.StatusBadRequest
	}
	if errors.Is(err, chromatogram.ErrNotFound) {
		return "CHROMATOGRAM_NOT_FOUND", http.StatusNotFound
	}
	if errors.Is(err, chromatogram.ErrPeakNotAnalyzed) {
		return "PEAKS_NOT_ANALYZED", http.StatusNotFound
	}
	return "INTERNAL_ERROR", http.StatusInternalServerError
}

func mapInstrumentError(err error) (string, int) {
	if errors.Is(err, instrument.ErrInvalidInput) {
		return "INVALID_INPUT", http.StatusBadRequest
	}
	if errors.Is(err, instrument.ErrInstrumentBusy) {
		return "INSTRUMENT_BUSY", http.StatusConflict
	}
	if errors.Is(err, instrument.ErrRunningNotComplete) {
		return "RUNNING_NOT_COMPLETE", http.StatusConflict
	}
	if errors.Is(err, instrument.ErrRunNotComplete) {
		return "RUN_NOT_COMPLETE", http.StatusConflict
	}
	if errors.Is(err, instrument.ErrNotFound) {
		return "INSTRUMENT_RUN_NOT_FOUND", http.StatusNotFound
	}
	var engErr *engineclient.EngineError
	if errors.As(err, &engErr) {
		return mapEngineError(err)
	}
	return "INTERNAL_ERROR", http.StatusInternalServerError
}

func mapCommsError(err error) (string, int) {
	if errors.Is(err, comms.ErrInvalidInput) {
		return "INVALID_INPUT", http.StatusBadRequest
	}
	if errors.Is(err, comms.ErrSessionNotFound) {
		return "COMMS_SESSION_NOT_FOUND", http.StatusNotFound
	}
	if errors.Is(err, comms.ErrSessionLimit) {
		return "SESSION_LIMIT", http.StatusConflict
	}
	if errors.Is(err, comms.ErrAlreadyRunning) {
		return "ALREADY_RUNNING", http.StatusConflict
	}
	if errors.Is(err, comms.ErrWriteVerifyFailed) {
		return "WRITE_VERIFY_FAILED", http.StatusInternalServerError
	}
	return "INTERNAL_ERROR", http.StatusInternalServerError
}

func mapOPCUAError(err error) (string, int) {
	if errors.Is(err, opcua.ErrInvalidInput) {
		return "INVALID_INPUT", http.StatusBadRequest
	}
	if errors.Is(err, opcua.ErrSessionNotFound) {
		return "COMMS_SESSION_NOT_FOUND", http.StatusNotFound
	}
	if errors.Is(err, opcua.ErrSessionLimit) {
		return "SESSION_LIMIT", http.StatusConflict
	}
	if errors.Is(err, opcua.ErrAlreadyRunning) {
		return "ALREADY_RUNNING", http.StatusConflict
	}
	if errors.Is(err, opcua.ErrWriteVerifyFailed) {
		return "WRITE_VERIFY_FAILED", http.StatusInternalServerError
	}
	return "INTERNAL_ERROR", http.StatusInternalServerError
}

func mapDiagnosisError(err error) (string, int) {
	if errors.Is(err, diagnosis.ErrInvalidInput) {
		return "INVALID_INPUT", http.StatusBadRequest
	}
	if errors.Is(err, diagnosis.ErrNotFound) {
		return "DIAGNOSIS_NOT_FOUND", http.StatusNotFound
	}
	if errors.Is(err, chromatogram.ErrPeakNotAnalyzed) {
		return "PEAKS_NOT_ANALYZED", http.StatusNotFound
	}
	if errors.Is(err, diagnosis.ErrModelUnavailable) {
		return "MODEL_UNAVAILABLE", http.StatusServiceUnavailable
	}
	return "INTERNAL_ERROR", http.StatusInternalServerError
}

func mapReportError(err error) (string, int) {
	if errors.Is(err, report.ErrInvalidInput) {
		return "INVALID_INPUT", http.StatusBadRequest
	}
	if errors.Is(err, report.ErrNotFound) {
		return "REPORT_NOT_FOUND", http.StatusNotFound
	}
	if errors.Is(err, chromatogram.ErrPeakNotAnalyzed) {
		return "PEAKS_NOT_ANALYZED", http.StatusNotFound
	}
	return "INTERNAL_ERROR", http.StatusInternalServerError
}

func mapTeachingError(err error) (string, int) {
	if errors.Is(err, teaching.ErrInvalidInput) {
		return "INVALID_INPUT", http.StatusBadRequest
	}
	if errors.Is(err, teaching.ErrNotFound) {
		return "TEACHING_LAB_NOT_FOUND", http.StatusNotFound
	}
	return "INTERNAL_ERROR", http.StatusInternalServerError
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
		case engineclient.ErrCodeInvalidInput, engineclient.ErrCodeOutOfRange, engineclient.ErrCodeCoarseSample, engineclient.ErrCodeMissingDs:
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
