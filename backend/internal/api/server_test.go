package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/columnlib"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/database"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/engineclient"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/experiment"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
)

type fakeEngine struct {
	version string
	err     error
	status  engineclient.Status
}

func (f *fakeEngine) Version() (string, error) {
	return f.version, f.err
}

func (f *fakeEngine) Status() engineclient.Status {
	return f.status
}

type fakeExpRepo struct {
	items map[string]experiment.Experiment
	order []string
}

func newFakeExpService() *experiment.Service {
	return experiment.NewService(&fakeExpRepo{items: make(map[string]experiment.Experiment)})
}

func (r *fakeExpRepo) Create(_ context.Context, exp experiment.Experiment) error {
	r.items[exp.ID] = exp
	r.order = append([]string{exp.ID}, r.order...)
	return nil
}

func (r *fakeExpRepo) GetByID(_ context.Context, id string) (experiment.Experiment, error) {
	exp, ok := r.items[id]
	if !ok {
		return experiment.Experiment{}, experiment.ErrNotFound
	}
	return exp, nil
}

func (r *fakeExpRepo) List(_ context.Context, limit, offset int) ([]experiment.Experiment, error) {
	if offset >= len(r.order) {
		return []experiment.Experiment{}, nil
	}
	end := offset + limit
	if end > len(r.order) {
		end = len(r.order)
	}
	out := make([]experiment.Experiment, 0, end-offset)
	for _, id := range r.order[offset:end] {
		out = append(out, r.items[id])
	}
	return out, nil
}

type fakeSimService struct {
	runs map[string]database.SimulationRun
}

func (f *fakeSimService) Preview(_ context.Context, in simulation.SimulationInput) (simulation.SimulationResult, error) {
	if err := in.Validate(); err != nil {
		return simulation.SimulationResult{}, err
	}
	return simulation.SimulationResult{
		ModelID:        simulation.ModelIDPipeline,
		ModelVersion:   simulation.ModelVersionPipeline,
		EngineVersion:  "0.1.0",
		DetectorType:   in.Detector.Type,
		ResponseUnit:   "mol/mol",
		TimeS:          []float64{0, 1},
		Response:       []float64{0, 0.1},
		ResultChecksum: "abc123",
	}, nil
}

func (f *fakeSimService) Run(_ context.Context, req simulation.RunRequest) (database.SimulationRun, simulation.SimulationResult, error) {
	if req.ExperimentID == "" {
		return database.SimulationRun{}, simulation.SimulationResult{}, simulation.ErrInvalidInput
	}
	run := database.SimulationRun{
		ID:             "run-001",
		ExperimentID:   req.ExperimentID,
		Status:         simulation.StatusDone,
		ModelID:        simulation.ModelIDPipeline,
		ModelVersion:   simulation.ModelVersionPipeline,
		EngineVersion:  "0.1.0",
		ResultChecksum: "abc123",
	}
	f.runs[run.ID] = run
	return run, simulation.SimulationResult{ResultChecksum: "abc123"}, nil
}

func (f *fakeSimService) GetRun(_ context.Context, id string) (database.SimulationRun, error) {
	run, ok := f.runs[id]
	if !ok {
		return database.SimulationRun{}, simulation.ErrNotFound
	}
	return run, nil
}

type fakeColRepo struct {
	cols []columnlib.ColumnRecord
}

func (f *fakeColRepo) ListAll(_ context.Context) ([]columnlib.ColumnRecord, error) {
	return f.cols, nil
}

func TestHealthEndpoint(t *testing.T) {
	h := NewRouter("0.1.0", &fakeEngine{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatalf("expected non-empty X-Request-Id header")
	}

	var resp apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}
	if !resp.OK || resp.RequestID == "" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestEngineVersionAndStatusSuccess(t *testing.T) {
	fe := &fakeEngine{
		version: "0.1.0",
		status: engineclient.Status{
			Loaded:       true,
			LibraryPath:  "gc_engine.dll",
			Version:      "0.1.0",
			ProbeChecked: true,
			ProbePassed:  true,
		},
	}
	h := NewRouter("0.1.0", fe)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/engine/version", nil)
	req.Header.Set("X-Request-Id", "req-custom-1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var resp apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}
	if !resp.OK || resp.RequestID != "req-custom-1" {
		t.Fatalf("unexpected response: %+v", resp)
	}

	reqStatus := httptest.NewRequest(http.MethodGet, "/api/v1/engine/status", nil)
	recStatus := httptest.NewRecorder()
	h.ServeHTTP(recStatus, reqStatus)
	if recStatus.Code != http.StatusOK {
		t.Fatalf("expected 200 for status, got %d", recStatus.Code)
	}
}

func TestEngineVersionReturnsUnifiedErrorWhenUnloaded(t *testing.T) {
	ec := engineclient.New("missing.dll")
	h := NewRouter("0.1.0", ec)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/engine/version", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
	var resp apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode json: %v", err)
	}
	if resp.OK || resp.Error == nil || resp.Error.Code != engineclient.ErrCodeNotLoaded {
		t.Fatalf("expected error code %s, got %+v", engineclient.ErrCodeNotLoaded, resp)
	}
}

func TestUnknownRouteReturnsUnifiedJSON404(t *testing.T) {
	h := NewRouter("0.1.0", &fakeEngine{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/nope", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("expected JSON content-type, got %q", rec.Header().Get("Content-Type"))
	}
	var resp apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("expected valid JSON body, got %q err=%v", rec.Body.String(), err)
	}
	if resp.OK || resp.RequestID == "" || resp.Error == nil || resp.Error.Code != "NOT_FOUND" {
		t.Fatalf("unexpected 404 response: %+v", resp)
	}
}

func TestExperimentsEndpoints(t *testing.T) {
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Experiments: newFakeExpService(),
	})

	body := []byte(`{"name":"Test Exp","description":"desc","params_snapshot":{"column_length_m":30.0}}`)
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/experiments", bytes.NewReader(body))
	recCreate := httptest.NewRecorder()
	h.ServeHTTP(recCreate, reqCreate)

	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", recCreate.Code, recCreate.Body.String())
	}

	var createEnvelope struct {
		OK   bool                  `json:"ok"`
		Data experiment.Experiment `json:"data"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &createEnvelope); err != nil {
		t.Fatalf("decode create response failed: %v", err)
	}
	if !createEnvelope.OK || createEnvelope.Data.ID == "" {
		t.Fatalf("unexpected create response: %+v", createEnvelope)
	}

	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/experiments/"+createEnvelope.Data.ID, nil)
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET by ID, got %d", recGet.Code)
	}

	reqList := httptest.NewRequest(http.MethodGet, "/api/v1/experiments", nil)
	recList := httptest.NewRecorder()
	h.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET list, got %d", recList.Code)
	}

	reqMissing := httptest.NewRequest(http.MethodGet, "/api/v1/experiments/exp-does-not-exist", nil)
	recMissing := httptest.NewRecorder()
	h.ServeHTTP(recMissing, reqMissing)
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing experiment, got %d", recMissing.Code)
	}
}

func TestSimulationEndpoints(t *testing.T) {
	simSvc := &fakeSimService{runs: make(map[string]database.SimulationRun)}
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Simulation: simSvc,
	})

	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/preview", bytes.NewReader([]byte(`{}`)))
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid preview, got %d", recBad.Code)
	}

	reqRun := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/run", bytes.NewReader([]byte(`{"experiment_id":"exp-1"}`)))
	recRun := httptest.NewRecorder()
	h.ServeHTTP(recRun, reqRun)
	if recRun.Code != http.StatusCreated {
		t.Fatalf("expected 201 for simulation run, got %d body=%s", recRun.Code, recRun.Body.String())
	}

	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/simulation/run-001", nil)
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET simulation run, got %d", recGet.Code)
	}

	reqMiss := httptest.NewRequest(http.MethodGet, "/api/v1/simulation/run-missing", nil)
	recMiss := httptest.NewRecorder()
	h.ServeHTTP(recMiss, reqMiss)
	if recMiss.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing run, got %d", recMiss.Code)
	}
}

func TestColumnsEndpoints(t *testing.T) {
	maxT := 598.15
	colSvc := columnlib.NewService(&fakeColRepo{
		cols: []columnlib.ColumnRecord{
			{
				ID:                    "col-01",
				ModelName:             "DB-1",
				MaxTempIsothermalK:    &maxT,
				SupportedCarrierGases: []string{"He", "H2", "N2"},
				SupportedDetectors:    []string{"TCD", "FID"},
			},
		},
	})
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Columns: colSvc,
	})

	reqList := httptest.NewRequest(http.MethodGet, "/api/v1/columns", nil)
	recList := httptest.NewRecorder()
	h.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/v1/columns, got %d", recList.Code)
	}

	reqFilter := httptest.NewRequest(http.MethodPost, "/api/v1/columns/filter", bytes.NewReader([]byte(`{"operating_temp_k":550,"carrier_gas":"He","detector_type":"FID"}`)))
	recFilter := httptest.NewRecorder()
	h.ServeHTTP(recFilter, reqFilter)
	if recFilter.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/v1/columns/filter, got %d body=%s", recFilter.Code, recFilter.Body.String())
	}

	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/columns/filter", bytes.NewReader([]byte(`{"operating_temp_k":-10}`)))
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative operating_temp_k, got %d", recBad.Code)
	}
}
