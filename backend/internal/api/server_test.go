package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

func (f *fakeSimService) ProgrammedPreview(_ context.Context, in simulation.ProgrammedPreviewInput, _ simulation.ColumnConstraintChecker) (simulation.ProgrammedPreviewResult, error) {
	if err := in.Validate(); err != nil {
		return simulation.ProgrammedPreviewResult{}, err
	}
	return simulation.ProgrammedPreviewResult{
		ModelID:               simulation.ModelIDPipeline + "+TP",
		ModelVersion:          simulation.ModelVersionPipeline,
		EngineVersion:         "0.1.0",
		DetectorType:          in.Detector.Type,
		ResponseUnit:          "mol/mol",
		TotalProgramDurationS: 120.0,
		MaxProgramTempK:       380.0,
		TimeS:                 []float64{0, 1},
		Response:              []float64{0, 0.2},
		ResultChecksum:        "tp-checksum",
	}, nil
}

func (f *fakeSimService) ProgrammedPreviewWithTrajectory(ctx context.Context, in simulation.ProgrammedPreviewInput, _ []simulation.TrajectoryPoint, colChecker simulation.ColumnConstraintChecker) (simulation.ProgrammedPreviewResult, error) {
	return f.ProgrammedPreview(ctx, in, colChecker)
}

func (f *fakeSimService) MassTransferPreview(_ context.Context, in simulation.MassTransferPreviewInput) (simulation.MassTransferPreviewResult, error) {
	if err := in.Validate(); err != nil {
		return simulation.MassTransferPreviewResult{}, err
	}
	return simulation.MassTransferPreviewResult{
		ModelID:        "M3-M4-M2",
		ModelVersion:   simulation.ModelVersionPipeline,
		EngineVersion:  "0.1.0",
		DetectorType:   in.Detector.Type,
		ResponseUnit:   "mol/mol",
		TimeS:          []float64{0, 1},
		Response:       []float64{0, 0.15},
		ResultChecksum: "m3m4-checksum",
	}, nil
}

func (f *fakeSimService) KovatsInvert(_ context.Context, in simulation.KovatsInvertInput) (simulation.KovatsInvertResult, error) {
	realSvc := simulation.NewService(nil, nil, nil)
	return realSvc.KovatsInvert(context.Background(), in)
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

type fakeCompareService struct{}

func (f *fakeCompareService) Compare(_ context.Context, req compare.CompareRequest) (compare.CompareResult, error) {
	if err := req.Validate(); err != nil {
		return compare.CompareResult{}, err
	}
	return compare.CompareResult{
		Count: len(req.ColumnIDs),
		Items: []compare.ColumnComparisonItem{
			{
				ColumnID:      req.ColumnIDs[0],
				Applicability: compare.ApplicabilityApplicable,
			},
		},
	}, nil
}

type memChromRepo struct {
	metas   map[string]chromatogram.ChromatogramMeta
	samples map[string][]chromatogram.SamplePoint
	peaks   map[string][]chromatogram.PeakRecord
	comps   map[string]chromatogram.PeakComparisonResult
}

func newMemChromRepo() *memChromRepo {
	return &memChromRepo{
		metas:   make(map[string]chromatogram.ChromatogramMeta),
		samples: make(map[string][]chromatogram.SamplePoint),
		peaks:   make(map[string][]chromatogram.PeakRecord),
		comps:   make(map[string]chromatogram.PeakComparisonResult),
	}
}

func (m *memChromRepo) InsertChromatogramWithSamples(_ context.Context, meta chromatogram.ChromatogramMeta, pts []chromatogram.SamplePoint) error {
	m.metas[meta.ID] = meta
	m.samples[meta.ID] = pts
	return nil
}

func (m *memChromRepo) GetMetaByID(_ context.Context, id string) (chromatogram.ChromatogramMeta, error) {
	meta, ok := m.metas[id]
	if !ok {
		return chromatogram.ChromatogramMeta{}, chromatogram.ErrNotFound
	}
	return meta, nil
}

func (m *memChromRepo) GetDetailByID(_ context.Context, id string, maxRows int) (chromatogram.ChromatogramDetail, error) {
	meta, ok := m.metas[id]
	if !ok {
		return chromatogram.ChromatogramDetail{}, chromatogram.ErrNotFound
	}
	pts := m.samples[id]
	trunc := len(pts) > maxRows
	outPts := pts
	if trunc {
		outPts = []chromatogram.SamplePoint{}
	}
	return chromatogram.ChromatogramDetail{
		ChromatogramMeta: meta,
		SamplesTruncated: trunc,
		Samples:          outPts,
	}, nil
}

func (m *memChromRepo) GetAllSamples(_ context.Context, id string) ([]chromatogram.SamplePoint, error) {
	if _, ok := m.metas[id]; !ok {
		return nil, chromatogram.ErrNotFound
	}
	return m.samples[id], nil
}

func (m *memChromRepo) ListMetas(_ context.Context, _, _ int) ([]chromatogram.ChromatogramMeta, error) {
	out := make([]chromatogram.ChromatogramMeta, 0, len(m.metas))
	for _, v := range m.metas {
		out = append(out, v)
	}
	return out, nil
}

func (m *memChromRepo) SavePeaks(_ context.Context, id string, analyzedAt string, peaks []chromatogram.PeakRecord) error {
	m.peaks[id] = peaks
	if meta, ok := m.metas[id]; ok {
		ts := analyzedAt
		if ts == "" {
			ts = time.Now().UTC().Format(time.RFC3339)
		}
		meta.AnalyzedAt = &ts
		m.metas[id] = meta
	}
	return nil
}

func (m *memChromRepo) GetPeaksByChromatogramID(_ context.Context, id string) ([]chromatogram.PeakRecord, error) {
	return m.peaks[id], nil
}

func (m *memChromRepo) SaveComparison(_ context.Context, comp chromatogram.PeakComparisonResult) error {
	m.comps[comp.ID] = comp
	return nil
}

func (m *memChromRepo) GetComparisonByID(_ context.Context, comparisonID string) (chromatogram.PeakComparisonResult, error) {
	c, ok := m.comps[comparisonID]
	if !ok {
		return chromatogram.PeakComparisonResult{}, chromatogram.ErrNotFound
	}
	return c, nil
}

func (m *memChromRepo) ListComparisonsByChromatogramID(_ context.Context, chromatogramID string) ([]chromatogram.PeakComparisonResult, error) {
	var out []chromatogram.PeakComparisonResult
	for _, c := range m.comps {
		if c.ChromatogramID == chromatogramID {
			out = append(out, c)
		}
	}
	return out, nil
}

func buildMultipartCSVReq(t *testing.T, filename, csvBody string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile failed: %v", err)
	}
	if _, err := fw.Write([]byte(csvBody)); err != nil {
		t.Fatalf("write csv failed: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer failed: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/data/import-csv", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestDataImportAnalyzeCompareAndReportEndpoints(t *testing.T) {
	chromSvc := chromatogram.NewService(newMemChromRepo())
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Chromatograms: chromSvc,
	})

	// 1. Invalid CSV -> 400
	reqBad := buildMultipartCSVReq(t, "bad.csv", "a,b\n0,1\n1,2\n")
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad CSV header, got %d body=%s", recBad.Code, recBad.Body.String())
	}

	// 2. Method not allowed on import-csv -> 405
	req405 := httptest.NewRequest(http.MethodGet, "/api/v1/data/import-csv", nil)
	rec405 := httptest.NewRecorder()
	h.ServeHTTP(rec405, req405)
	if rec405.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET import-csv, got %d", rec405.Code)
	}

	// 3. Valid CSV import -> 201
	csvData := "time_s,response\n0.0,0.0\n1.0,1.0\n2.0,5.0\n3.0,1.0\n4.0,0.0\n"
	reqImp := buildMultipartCSVReq(t, "sample.csv", csvData)
	recImp := httptest.NewRecorder()
	h.ServeHTTP(recImp, reqImp)
	if recImp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for import-csv, got %d body=%s", recImp.Code, recImp.Body.String())
	}

	var impEnv struct {
		OK   bool                          `json:"ok"`
		Data chromatogram.ChromatogramMeta `json:"data"`
	}
	if err := json.Unmarshal(recImp.Body.Bytes(), &impEnv); err != nil || !impEnv.OK || impEnv.Data.ID == "" {
		t.Fatalf("decode import response failed: %v %+v", err, impEnv)
	}
	chrID := impEnv.Data.ID

	// 4. List chromatograms -> 200
	reqList := httptest.NewRequest(http.MethodGet, "/api/v1/data/chromatograms", nil)
	recList := httptest.NewRecorder()
	h.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("expected 200 for list chromatograms, got %d", recList.Code)
	}

	// 5. Detail -> 200; unknown id -> 404
	reqDet := httptest.NewRequest(http.MethodGet, "/api/v1/data/chromatograms/"+chrID, nil)
	recDet := httptest.NewRecorder()
	h.ServeHTTP(recDet, reqDet)
	if recDet.Code != http.StatusOK {
		t.Fatalf("expected 200 for chromatogram detail, got %d", recDet.Code)
	}

	reqMiss := httptest.NewRequest(http.MethodGet, "/api/v1/data/chromatograms/chr-unknown", nil)
	recMiss := httptest.NewRecorder()
	h.ServeHTTP(recMiss, reqMiss)
	if recMiss.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown chromatogram, got %d", recMiss.Code)
	}

	// 6. Get peaks before analyze -> 404
	reqPeaksBefore := httptest.NewRequest(http.MethodGet, "/api/v1/data/chromatograms/"+chrID+"/peaks", nil)
	recPeaksBefore := httptest.NewRecorder()
	h.ServeHTTP(recPeaksBefore, reqPeaksBefore)
	if recPeaksBefore.Code != http.StatusNotFound {
		t.Fatalf("expected 404 before analyze, got %d", recPeaksBefore.Code)
	}

	// Report before analyze -> 200 with "尚未执行峰分析"
	reqRepRaw := httptest.NewRequest(http.MethodGet, "/api/v1/data/chromatograms/"+chrID+"/report", nil)
	recRepRaw := httptest.NewRecorder()
	h.ServeHTTP(recRepRaw, reqRepRaw)
	if recRepRaw.Code != http.StatusOK || !strings.Contains(recRepRaw.Body.String(), "尚未执行峰分析") {
		t.Fatalf("unexpected report before analyze: status=%d body=%s", recRepRaw.Code, recRepRaw.Body.String())
	}

	// Compare before analyze -> 404
	reqCmpBefore := httptest.NewRequest(http.MethodPost, "/api/v1/data/chromatograms/"+chrID+"/compare", bytes.NewReader([]byte(`{"simulated_peaks":[]}`)))
	recCmpBefore := httptest.NewRecorder()
	h.ServeHTTP(recCmpBefore, reqCmpBefore)
	if recCmpBefore.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for compare before analyze, got %d", recCmpBefore.Code)
	}

	// 7. Analyze peaks -> 200, then GET peaks -> 200
	reqAn := httptest.NewRequest(http.MethodPost, "/api/v1/data/chromatograms/"+chrID+"/analyze", nil)
	recAn := httptest.NewRecorder()
	h.ServeHTTP(recAn, reqAn)
	if recAn.Code != http.StatusOK {
		t.Fatalf("expected 200 for analyze, got %d", recAn.Code)
	}

	reqPeaksAfter := httptest.NewRequest(http.MethodGet, "/api/v1/data/chromatograms/"+chrID+"/peaks", nil)
	recPeaksAfter := httptest.NewRecorder()
	h.ServeHTTP(recPeaksAfter, reqPeaksAfter)
	if recPeaksAfter.Code != http.StatusOK {
		t.Fatalf("expected 200 for get peaks after analyze, got %d", recPeaksAfter.Code)
	}

	// Compare peaks -> 201
	cmpPayload := []byte(`{"tolerance_s":1.0,"simulated_peaks":[{"component":"Peak1","tr_s":2.0,"height":5.0,"area":10.0,"wh_s":1.5}]}`)
	reqCmp := httptest.NewRequest(http.MethodPost, "/api/v1/data/chromatograms/"+chrID+"/compare", bytes.NewReader(cmpPayload))
	recCmp := httptest.NewRecorder()
	h.ServeHTTP(recCmp, reqCmp)
	if recCmp.Code != http.StatusCreated {
		t.Fatalf("expected 201 for compare, got %d body=%s", recCmp.Code, recCmp.Body.String())
	}

	var cmpEnv struct {
		OK   bool                              `json:"ok"`
		Data chromatogram.PeakComparisonResult `json:"data"`
	}
	if err := json.Unmarshal(recCmp.Body.Bytes(), &cmpEnv); err != nil || !cmpEnv.OK || cmpEnv.Data.ID == "" {
		t.Fatalf("decode compare response failed: %v %+v", err, cmpEnv)
	}

	// GET comparison by ID & list comparisons
	reqGetCmp := httptest.NewRequest(http.MethodGet, "/api/v1/data/comparisons/"+cmpEnv.Data.ID, nil)
	recGetCmp := httptest.NewRecorder()
	h.ServeHTTP(recGetCmp, reqGetCmp)
	if recGetCmp.Code != http.StatusOK {
		t.Fatalf("expected 200 for get comparison, got %d", recGetCmp.Code)
	}

	reqListCmp := httptest.NewRequest(http.MethodGet, "/api/v1/data/chromatograms/"+chrID+"/comparisons", nil)
	recListCmp := httptest.NewRecorder()
	h.ServeHTTP(recListCmp, reqListCmp)
	if recListCmp.Code != http.StatusOK {
		t.Fatalf("expected 200 for list comparisons, got %d", recListCmp.Code)
	}

	// GET report -> 200 with attachment header & Markdown content
	reqRep := httptest.NewRequest(http.MethodGet, "/api/v1/data/chromatograms/"+chrID+"/report", nil)
	recRep := httptest.NewRecorder()
	h.ServeHTTP(recRep, reqRep)
	if recRep.Code != http.StatusOK {
		t.Fatalf("expected 200 for report, got %d", recRep.Code)
	}
	if !strings.Contains(recRep.Header().Get("Content-Disposition"), chrID+"-report.md") {
		t.Fatalf("unexpected Content-Disposition: %q", recRep.Header().Get("Content-Disposition"))
	}

	// Report on unknown ID -> 404; POST report -> 405
	reqRep404 := httptest.NewRequest(http.MethodGet, "/api/v1/data/chromatograms/chr-missing/report", nil)
	recRep404 := httptest.NewRecorder()
	h.ServeHTTP(recRep404, reqRep404)
	if recRep404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing chromatogram report, got %d", recRep404.Code)
	}

	reqRep405 := httptest.NewRequest(http.MethodPost, "/api/v1/data/chromatograms/"+chrID+"/report", nil)
	recRep405 := httptest.NewRecorder()
	h.ServeHTTP(recRep405, reqRep405)
	if recRep405.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST report, got %d", recRep405.Code)
	}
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

	// GET by ID
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/experiments/"+createEnvelope.Data.ID, nil)
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET by ID, got %d", recGet.Code)
	}

	// GET list
	reqList := httptest.NewRequest(http.MethodGet, "/api/v1/experiments", nil)
	recList := httptest.NewRecorder()
	h.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET list, got %d", recList.Code)
	}

	// GET missing ID -> 404 JSON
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

func TestProgrammedAndMassTransferEndpoints(t *testing.T) {
	simSvc := &fakeSimService{runs: make(map[string]database.SimulationRun)}
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Simulation: simSvc,
	})

	// Invalid programmed-preview -> 400
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/programmed-preview", bytes.NewReader([]byte(`{"temperature_program":{"initial_temp_k":350,"ramps":[{"ramp_rate_k_per_min":-1,"target_temp_k":370}]}}`)))
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative ramp rate, got %d body=%s", recBad.Code, recBad.Body.String())
	}

	// Valid programmed-preview -> 200
	validPayload := []byte(`{
		"column":{"column_length_m":30,"inner_diameter_m":0.00025,"linear_velocity_m_s":0.3,"van_deemter_b_m2_s":4.5e-5,"van_deemter_c_s":5.0e-4,"flow_mode":1},
		"carrier":{"name":"He","molar_mass_kg_mol":0.0040026,"thermal_cond_w_m_k":0.15,"carrier_mass_flow_kg_s":1.924e-9,"temperature_mode":"isothermal","column_temperature_k":373.15},
		"components":[{"name":"Methane","capacity_factor":0.5,"peak_area_mole_fraction_s":0.02,"molar_mass_kg_mol":0.01604,"thermal_cond_w_m_k":0.034,"effective_carbon_number":1,"van_t_hoff":{"has_params":true,"ref_temp_k":373.15,"ref_k_prime":0.5,"delta_h_j_per_mol":15000}}],
		"sampling":{"start_time_s":0,"end_time_s":120,"sample_interval_s":0.05},
		"detector":{"type":"TCD","tcd_sensitivity_per_w_m_k":2.0,"saturation_limit_mol_mol":1.0},
		"temperature_program":{"initial_temp_k":353.15,"initial_hold_s":30,"ramps":[{"ramp_rate_k_per_min":10,"target_temp_k":393.15}],"final_hold_s":30}
	}`)
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/programmed-preview", bytes.NewReader(validPayload))
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for programmed-preview, got %d body=%s", recOK.Code, recOK.Body.String())
	}

	// Missing Ds in mass-transfer-preview -> 400
	reqMtBad := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/mass-transfer-preview", bytes.NewReader([]byte(`{}`)))
	recMtBad := httptest.NewRecorder()
	h.ServeHTTP(recMtBad, reqMtBad)
	if recMtBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid mass-transfer-preview, got %d", recMtBad.Code)
	}

	// Valid mass-transfer-preview -> 200
	validMtPayload := []byte(`{
		"column":{"column_geometry":"capillary","column_length_m":30,"inner_diameter_m":0.00025,"film_thickness_m":0.00000025,"linear_velocity_m_s":0.3,"flow_mode":1},
		"carrier":{"name":"He","molar_mass_kg_mol":0.0040026,"thermal_cond_w_m_k":0.15,"carrier_mass_flow_kg_s":1.924e-9,"temperature_mode":"isothermal","column_temperature_k":373.15},
		"components":[{"name":"Methane","capacity_factor":2.0,"peak_area_mole_fraction_s":0.02,"molar_mass_kg_mol":0.01604,"thermal_cond_w_m_k":0.034,"effective_carbon_number":1,"mobile_diffusivity_m2_s":3.5e-5,"stationary_diffusivity_m2_s":1.0e-10,"emg_tau_s":0.2}],
		"sampling":{"start_time_s":0,"end_time_s":400,"sample_interval_s":0.05},
		"detector":{"type":"TCD","tcd_sensitivity_per_w_m_k":2.0,"saturation_limit_mol_mol":1.0}
	}`)
	reqMtOK := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/mass-transfer-preview", bytes.NewReader(validMtPayload))
	recMtOK := httptest.NewRecorder()
	h.ServeHTTP(recMtOK, reqMtOK)
	if recMtOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for mass-transfer-preview, got %d body=%s", recMtOK.Code, recMtOK.Body.String())
	}

	// Kovats invert out-of-range -> 400
	reqInvBad := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/kovats-invert", bytes.NewReader([]byte(`{"mode":"programmed","target_index":1250,"alkane_ladder":[{"carbon_number":10,"tr_s":300},{"carbon_number":11,"tr_s":360}]}`)))
	recInvBad := httptest.NewRecorder()
	h.ServeHTTP(recInvBad, reqInvBad)
	if recInvBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for out-of-range kovats-invert, got %d body=%s", recInvBad.Code, recInvBad.Body.String())
	}

	// Kovats invert valid -> 200
	reqInvOK := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/kovats-invert", bytes.NewReader([]byte(`{"mode":"programmed","target_index":1025,"alkane_ladder":[{"carbon_number":10,"tr_s":300},{"carbon_number":11,"tr_s":360}]}`)))
	recInvOK := httptest.NewRecorder()
	h.ServeHTTP(recInvOK, reqInvOK)
	if recInvOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid kovats-invert, got %d body=%s", recInvOK.Code, recInvOK.Body.String())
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

func TestColumnsCompareEndpoint(t *testing.T) {
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Compare: &fakeCompareService{},
	})

	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/columns/compare", bytes.NewReader([]byte(`{"column_ids":[],"experiment_id":"exp-1","pressure":{"carrier_viscosity_pa_s":2.3e-5,"outlet_pressure_pa":101325}}`)))
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty column_ids, got %d body=%s", recBad.Code, recBad.Body.String())
	}

	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/columns/compare", bytes.NewReader([]byte(`{"column_ids":["col-01"],"experiment_id":"exp-1","pressure":{"carrier_viscosity_pa_s":2.3e-5,"outlet_pressure_pa":101325}}`)))
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid compare request, got %d body=%s", recOK.Code, recOK.Body.String())
	}
}

func TestInstrumentEndpoints(t *testing.T) {
	simSvc := &fakeSimService{runs: make(map[string]database.SimulationRun)}
	instSvc := instrument.NewService(nil, simSvc, nil)
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Instrument: instSvc,
	})

	// GET /api/v1/instrument -> 200
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/instrument", nil)
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET /api/v1/instrument, got %d", recGet.Code)
	}

	// POST /api/v1/instrument with Kp <= 0 -> 400
	reqBadCfg := httptest.NewRequest(http.MethodPost, "/api/v1/instrument", bytes.NewReader([]byte(`{"oven":{"setpoint_temp_k":353.15,"current_temp_k":353.15,"pid_kp":0,"pid_ki":0.05,"pid_kd":0.5}}`)))
	recBadCfg := httptest.NewRecorder()
	h.ServeHTTP(recBadCfg, reqBadCfg)
	if recBadCfg.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for Kp <= 0, got %d body=%s", recBadCfg.Code, recBadCfg.Body.String())
	}

	// DELETE /api/v1/instrument -> 405
	req405 := httptest.NewRequest(http.MethodDelete, "/api/v1/instrument", nil)
	rec405 := httptest.NewRecorder()
	h.ServeHTTP(rec405, req405)
	if rec405.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for DELETE /api/v1/instrument, got %d", rec405.Code)
	}

	// GET /api/v1/instrument/runs/irun-missing -> 404
	req404 := httptest.NewRequest(http.MethodGet, "/api/v1/instrument/runs/irun-missing", nil)
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown run id, got %d", rec404.Code)
	}

	// GET /api/v1/instrument/runs/irun-missing/result -> 404
	reqRes404 := httptest.NewRequest(http.MethodGet, "/api/v1/instrument/runs/irun-missing/result", nil)
	recRes404 := httptest.NewRecorder()
	h.ServeHTTP(recRes404, reqRes404)
	if recRes404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown run result, got %d", recRes404.Code)
	}
}

func TestCommsModbusEndpoints(t *testing.T) {
	commsSvc := comms.NewService()
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Comms: commsSvc,
	})

	createdIDs := make([]string, 0, comms.MaxModbusSessions)
	for i := 0; i < comms.MaxModbusSessions; i++ {
		reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/comms/modbus/sessions", bytes.NewReader([]byte(`{}`)))
		recCreate := httptest.NewRecorder()
		h.ServeHTTP(recCreate, reqCreate)
		if recCreate.Code != http.StatusCreated {
			t.Fatalf("expected 201 for create modbus session #%d, got %d body=%s", i+1, recCreate.Code, recCreate.Body.String())
		}
		var env struct {
			OK   bool                 `json:"ok"`
			Data comms.SessionSummary `json:"data"`
		}
		if err := json.Unmarshal(recCreate.Body.Bytes(), &env); err != nil || !env.OK || env.Data.ID == "" {
			t.Fatalf("decode create session failed: %v %+v", err, env)
		}
		createdIDs = append(createdIDs, env.Data.ID)
	}
	defer func() {
		for _, id := range createdIDs {
			_ = commsSvc.DeleteSession(id)
		}
	}()

	// 5th session -> 409 SESSION_LIMIT
	reqLim := httptest.NewRequest(http.MethodPost, "/api/v1/comms/modbus/sessions", bytes.NewReader([]byte(`{}`)))
	recLim := httptest.NewRecorder()
	h.ServeHTTP(recLim, reqLim)
	if recLim.Code != http.StatusConflict || !bytes.Contains(recLim.Body.Bytes(), []byte("SESSION_LIMIT")) {
		t.Fatalf("expected 409 SESSION_LIMIT on 5th session, got %d body=%s", recLim.Code, recLim.Body.String())
	}

	sid := createdIDs[0]

	// Write valid register 40001 and verify read-back
	reqOKW := httptest.NewRequest(http.MethodPost, "/api/v1/comms/modbus/sessions/"+sid+"/write", bytes.NewReader([]byte(`{"address":40001,"values":[36000]}`)))
	recOKW := httptest.NewRecorder()
	h.ServeHTTP(recOKW, reqOKW)
	if recOKW.Code != http.StatusOK || !bytes.Contains(recOKW.Body.Bytes(), []byte("36000")) {
		t.Fatalf("expected 200 with read-back 36000, got %d body=%s", recOKW.Code, recOKW.Body.String())
	}

	// Write out-of-range address -> 400
	reqBadW := httptest.NewRequest(http.MethodPost, "/api/v1/comms/modbus/sessions/"+sid+"/write", bytes.NewReader([]byte(`{"address":40009,"values":[1]}`)))
	recBadW := httptest.NewRecorder()
	h.ServeHTTP(recBadW, reqBadW)
	if recBadW.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for out-of-range register, got %d", recBadW.Code)
	}

	// Start -> 200, duplicate start while RUNNING -> 409 ALREADY_RUNNING
	reqStart := httptest.NewRequest(http.MethodPost, "/api/v1/comms/modbus/sessions/"+sid+"/start", nil)
	recStart := httptest.NewRecorder()
	h.ServeHTTP(recStart, reqStart)
	if recStart.Code != http.StatusOK {
		t.Fatalf("expected 200 for start session, got %d body=%s", recStart.Code, recStart.Body.String())
	}
	reqStartBusy := httptest.NewRequest(http.MethodPost, "/api/v1/comms/modbus/sessions/"+sid+"/start", nil)
	recStartBusy := httptest.NewRecorder()
	h.ServeHTTP(recStartBusy, reqStartBusy)
	if recStartBusy.Code != http.StatusConflict || !bytes.Contains(recStartBusy.Body.Bytes(), []byte("ALREADY_RUNNING")) {
		t.Fatalf("expected 409 ALREADY_RUNNING on duplicate start, got %d body=%s", recStartBusy.Code, recStartBusy.Body.String())
	}

	// DELETE session -> 200, then GET -> 404
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/comms/modbus/sessions/"+sid, nil)
	recDel := httptest.NewRecorder()
	h.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("expected 200 for delete session, got %d", recDel.Code)
	}
	reqGet404 := httptest.NewRequest(http.MethodGet, "/api/v1/comms/modbus/sessions/"+sid, nil)
	recGet404 := httptest.NewRecorder()
	h.ServeHTTP(recGet404, reqGet404)
	if recGet404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", recGet404.Code)
	}
}

func TestCommsOPCUAEndpoints(t *testing.T) {
	opcuaSvc := opcua.NewService()
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		OPCUA: opcuaSvc,
	})

	createdIDs := make([]string, 0, opcua.MaxOPCUASessions)
	for i := 0; i < opcua.MaxOPCUASessions; i++ {
		reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/comms/opcua/sessions", bytes.NewReader([]byte(`{}`)))
		recCreate := httptest.NewRecorder()
		h.ServeHTTP(recCreate, reqCreate)
		if recCreate.Code != http.StatusCreated {
			t.Fatalf("expected 201 for create opcua session #%d, got %d body=%s", i+1, recCreate.Code, recCreate.Body.String())
		}
		var env struct {
			OK   bool                 `json:"ok"`
			Data opcua.SessionSummary `json:"data"`
		}
		if err := json.Unmarshal(recCreate.Body.Bytes(), &env); err != nil || !env.OK || env.Data.ID == "" {
			t.Fatalf("decode create opcua session failed: %v %+v", err, env)
		}
		createdIDs = append(createdIDs, env.Data.ID)
	}
	defer func() {
		for _, id := range createdIDs {
			_ = opcuaSvc.DeleteSession(id)
		}
	}()

	// 5th session -> 409 SESSION_LIMIT
	reqLim := httptest.NewRequest(http.MethodPost, "/api/v1/comms/opcua/sessions", bytes.NewReader([]byte(`{}`)))
	recLim := httptest.NewRecorder()
	h.ServeHTTP(recLim, reqLim)
	if recLim.Code != http.StatusConflict || !bytes.Contains(recLim.Body.Bytes(), []byte("SESSION_LIMIT")) {
		t.Fatalf("expected 409 SESSION_LIMIT, got %d body=%s", recLim.Code, recLim.Body.String())
	}

	sid := createdIDs[0]

	// Write valid node & verify read-back
	reqOKW := httptest.NewRequest(http.MethodPost, "/api/v1/comms/opcua/sessions/"+sid+"/write", bytes.NewReader([]byte(`{"node_id":"ns=2;s=OvenSetpoint","value":360.5}`)))
	recOKW := httptest.NewRecorder()
	h.ServeHTTP(recOKW, reqOKW)
	if recOKW.Code != http.StatusOK || !bytes.Contains(recOKW.Body.Bytes(), []byte("360.5")) {
		t.Fatalf("expected 200 with read-back 360.5, got %d body=%s", recOKW.Code, recOKW.Body.String())
	}

	// Write out-of-range -> 400
	reqBadW := httptest.NewRequest(http.MethodPost, "/api/v1/comms/opcua/sessions/"+sid+"/write", bytes.NewReader([]byte(`{"node_id":"ns=2;s=OvenSetpoint","value":700}`)))
	recBadW := httptest.NewRecorder()
	h.ServeHTTP(recBadW, reqBadW)
	if recBadW.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for out-of-range write, got %d", recBadW.Code)
	}

	// Start -> 200, duplicate start -> 409 ALREADY_RUNNING, abort -> 200 idempotent
	reqStart := httptest.NewRequest(http.MethodPost, "/api/v1/comms/opcua/sessions/"+sid+"/start", nil)
	recStart := httptest.NewRecorder()
	h.ServeHTTP(recStart, reqStart)
	if recStart.Code != http.StatusOK {
		t.Fatalf("expected 200 for start, got %d body=%s", recStart.Code, recStart.Body.String())
	}
	reqStart2 := httptest.NewRequest(http.MethodPost, "/api/v1/comms/opcua/sessions/"+sid+"/start", nil)
	recStart2 := httptest.NewRecorder()
	h.ServeHTTP(recStart2, reqStart2)
	if recStart2.Code != http.StatusConflict {
		t.Fatalf("expected 409 ALREADY_RUNNING, got %d", recStart2.Code)
	}
	reqAbort := httptest.NewRequest(http.MethodPost, "/api/v1/comms/opcua/sessions/"+sid+"/abort", nil)
	recAbort := httptest.NewRecorder()
	h.ServeHTTP(recAbort, reqAbort)
	if recAbort.Code != http.StatusOK {
		t.Fatalf("expected 200 for abort, got %d", recAbort.Code)
	}

	// DELETE -> 200, then GET -> 404
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/comms/opcua/sessions/"+sid, nil)
	recDel := httptest.NewRecorder()
	h.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("expected 200 for delete, got %d", recDel.Code)
	}
	reqGet404 := httptest.NewRequest(http.MethodGet, "/api/v1/comms/opcua/sessions/"+sid, nil)
	recGet404 := httptest.NewRecorder()
	h.ServeHTTP(recGet404, reqGet404)
	if recGet404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", recGet404.Code)
	}
}

type fakeDiagRepo struct {
	cases []diagnosis.DiagnosisCase
}

func (f *fakeDiagRepo) ListCases(_ context.Context) ([]diagnosis.DiagnosisCase, error) {
	return f.cases, nil
}

func (f *fakeDiagRepo) GetCaseByID(_ context.Context, id string) (diagnosis.DiagnosisCase, error) {
	for _, c := range f.cases {
		if c.ID == id {
			return c, nil
		}
	}
	return diagnosis.DiagnosisCase{}, diagnosis.ErrNotFound
}

func TestDiagnosisEndpoints(t *testing.T) {
	chromRepo := newMemChromRepo()
	chromSvc := chromatogram.NewService(chromRepo)
	seedCases := []diagnosis.DiagnosisCase{
		{ID: "case-01", Title: "基线漂移", FaultCode: diagnosis.FaultBaselineDrift, ExpectedSeverity: diagnosis.SeverityWarning, Checks: []diagnosis.DiagnosisCaseCheck{{ID: "chk-1", CaseID: "case-01", CheckText: "检查检测器温度是否稳定", SortOrder: 1}}},
	}
	diagSvc := diagnosis.NewService(&fakeDiagRepo{cases: seedCases}, chromSvc, nil)
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Chromatograms: chromSvc,
		Diagnosis:     diagSvc,
	})

	// 1. GET /api/v1/diagnosis/cases -> 200
	reqList := httptest.NewRequest(http.MethodGet, "/api/v1/diagnosis/cases", nil)
	recList := httptest.NewRecorder()
	h.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK || !bytes.Contains(recList.Body.Bytes(), []byte("BASELINE_DRIFT")) {
		t.Fatalf("expected 200 with cases, got %d body=%s", recList.Code, recList.Body.String())
	}

	// 2. GET /api/v1/diagnosis/cases/case-01 -> 200; unknown -> 404
	reqOne := httptest.NewRequest(http.MethodGet, "/api/v1/diagnosis/cases/case-01", nil)
	recOne := httptest.NewRecorder()
	h.ServeHTTP(recOne, reqOne)
	if recOne.Code != http.StatusOK || !bytes.Contains(recOne.Body.Bytes(), []byte("检查检测器温度是否稳定")) {
		t.Fatalf("expected 200 with check item, got %d body=%s", recOne.Code, recOne.Body.String())
	}
	reqMissCase := httptest.NewRequest(http.MethodGet, "/api/v1/diagnosis/cases/case-missing", nil)
	recMissCase := httptest.NewRecorder()
	h.ServeHTTP(recMissCase, reqMissCase)
	if recMissCase.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown case, got %d", recMissCase.Code)
	}

	// 3. POST /api/v1/diagnosis/analyze on unknown chromatogram -> 404
	reqMissChr := httptest.NewRequest(http.MethodPost, "/api/v1/diagnosis/analyze", bytes.NewReader([]byte(`{"chromatogram_id":"chr-missing"}`)))
	recMissChr := httptest.NewRecorder()
	h.ServeHTTP(recMissChr, reqMissChr)
	if recMissChr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown chromatogram, got %d", recMissChr.Code)
	}
}

func TestDiagnosisPredictEndpoints(t *testing.T) {
	chromRepo := newMemChromRepo()
	chromSvc := chromatogram.NewService(chromRepo)
	diagNoModel := diagnosis.NewServiceWithoutModel(&fakeDiagRepo{}, chromSvc, nil)
	h503 := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Chromatograms: chromSvc,
		Diagnosis:     diagNoModel,
	})

	// 1. Model unavailable -> 503 MODEL_UNAVAILABLE
	req503 := httptest.NewRequest(http.MethodPost, "/api/v1/diagnosis/predict", bytes.NewReader([]byte(`{"chromatogram_id":"chr-1"}`)))
	rec503 := httptest.NewRecorder()
	h503.ServeHTTP(rec503, req503)
	if rec503.Code != http.StatusServiceUnavailable || !bytes.Contains(rec503.Body.Bytes(), []byte("MODEL_UNAVAILABLE")) {
		t.Fatalf("expected 503 MODEL_UNAVAILABLE, got %d body=%s", rec503.Code, rec503.Body.String())
	}

	// Import two chromatograms: one unanalyzed, one analyzed (clean Gaussian peak -> NO_FAULT)
	csvData := []byte("time_s,response\n0,0\n1,0\n2,0\n3,1\n4,5\n5,10\n6,5\n7,1\n8,0\n9,0\n10,0\n")
	metaUnanalyzed, err := chromSvc.ImportCSV(context.Background(), "unanalyzed.csv", csvData)
	if err != nil {
		t.Fatalf("ImportCSV unanalyzed failed: %v", err)
	}
	metaAnalyzed, err := chromSvc.ImportCSV(context.Background(), "analyzed.csv", csvData)
	if err != nil {
		t.Fatalf("ImportCSV analyzed failed: %v", err)
	}
	if _, err := chromSvc.AnalyzePeaks(context.Background(), metaAnalyzed.ID); err != nil {
		t.Fatalf("AnalyzePeaks failed: %v", err)
	}

	diagSvc := diagnosis.NewService(&fakeDiagRepo{}, chromSvc, nil)
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Chromatograms: chromSvc,
		Diagnosis:     diagSvc,
	})

	// 2. Predict on unknown chromatogram -> 404
	reqMiss := httptest.NewRequest(http.MethodPost, "/api/v1/diagnosis/predict", bytes.NewReader([]byte(`{"chromatogram_id":"chr-missing"}`)))
	recMiss := httptest.NewRecorder()
	h.ServeHTTP(recMiss, reqMiss)
	if recMiss.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for predict on unknown chromatogram, got %d", recMiss.Code)
	}

	// 3. Predict on unanalyzed chromatogram -> 404 PEAKS_NOT_ANALYZED
	reqUnan := httptest.NewRequest(http.MethodPost, "/api/v1/diagnosis/predict", bytes.NewReader([]byte(`{"chromatogram_id":"`+metaUnanalyzed.ID+`"}`)))
	recUnan := httptest.NewRecorder()
	h.ServeHTTP(recUnan, reqUnan)
	if recUnan.Code != http.StatusNotFound || !bytes.Contains(recUnan.Body.Bytes(), []byte("PEAKS_NOT_ANALYZED")) {
		t.Fatalf("expected 404 PEAKS_NOT_ANALYZED, got %d body=%s", recUnan.Code, recUnan.Body.String())
	}

	// 4. Predict 200: 11 classes, prob sum == 1, missing_features non-empty, agreement == agree
	reqPred := httptest.NewRequest(http.MethodPost, "/api/v1/diagnosis/predict", bytes.NewReader([]byte(`{"chromatogram_id":"`+metaAnalyzed.ID+`"}`)))
	recPred := httptest.NewRecorder()
	h.ServeHTTP(recPred, reqPred)
	if recPred.Code != http.StatusOK {
		t.Fatalf("expected 200 for predict, got %d body=%s", recPred.Code, recPred.Body.String())
	}
	var predEnv struct {
		OK   bool                    `json:"ok"`
		Data diagnosis.PredictOutput `json:"data"`
	}
	if err := json.Unmarshal(recPred.Body.Bytes(), &predEnv); err != nil || !predEnv.OK {
		t.Fatalf("decode predict response failed: %v", err)
	}
	if len(predEnv.Data.Probabilities) != 11 {
		t.Fatalf("expected 11 classes, got %d", len(predEnv.Data.Probabilities))
	}
	sum := 0.0
	for _, p := range predEnv.Data.Probabilities {
		sum += p.Probability
	}
	if sum < 0.999999 || sum > 1.000001 {
		t.Fatalf("expected probability sum == 1, got %f", sum)
	}
	if len(predEnv.Data.MissingFeatures) == 0 {
		t.Fatalf("expected non-empty missing_features when controls omitted")
	}
	if predEnv.Data.Agreement.Status != diagnosis.AgreementAgree {
		t.Fatalf("expected agreement=agree, got %+v", predEnv.Data.Agreement)
	}

	// 5. Analyze 200 regression check (response structure unchanged)
	reqAn200 := httptest.NewRequest(http.MethodPost, "/api/v1/diagnosis/analyze", bytes.NewReader([]byte(`{"chromatogram_id":"`+metaAnalyzed.ID+`"}`)))
	recAn200 := httptest.NewRecorder()
	h.ServeHTTP(recAn200, reqAn200)
	if recAn200.Code != http.StatusOK || !bytes.Contains(recAn200.Body.Bytes(), []byte(`"findings"`)) || !bytes.Contains(recAn200.Body.Bytes(), []byte(`"skipped"`)) {
		t.Fatalf("expected 200 analyze with findings & skipped, got %d body=%s", recAn200.Code, recAn200.Body.String())
	}
}

type memReportRepo struct {
	order []string
	items map[string]report.ReportRecord
}

func newMemReportRepo() *memReportRepo {
	return &memReportRepo{items: make(map[string]report.ReportRecord)}
}

func (m *memReportRepo) CreateReport(_ context.Context, rec report.ReportRecord) error {
	m.items[rec.ID] = rec
	m.order = append([]string{rec.ID}, m.order...)
	return nil
}

func (m *memReportRepo) GetReportByID(_ context.Context, id string) (report.ReportRecord, error) {
	rec, ok := m.items[id]
	if !ok {
		return report.ReportRecord{}, report.ErrNotFound
	}
	return rec, nil
}

func (m *memReportRepo) ListReports(_ context.Context, limit, offset int) ([]report.ReportSummary, error) {
	out := make([]report.ReportSummary, 0)
	for i := offset; i < len(m.order) && len(out) < limit; i++ {
		rec := m.items[m.order[i]]
		out = append(out, report.ReportSummary{ID: rec.ID, Title: rec.Title, Kind: rec.Kind, CreatedAt: rec.CreatedAt})
	}
	return out, nil
}

func (m *memReportRepo) DeleteReport(_ context.Context, id string) error {
	if _, ok := m.items[id]; !ok {
		return report.ErrNotFound
	}
	delete(m.items, id)
	for i, v := range m.order {
		if v == id {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	return nil
}

func TestReportCenterEndpointsAndP52Regression(t *testing.T) {
	chromRepo := newMemChromRepo()
	chromSvc := chromatogram.NewService(chromRepo)
	diagSvc := diagnosis.NewService(&fakeDiagRepo{}, chromSvc, nil)
	repSvc := report.NewService(newMemReportRepo(), "0.1.0", chromSvc, nil, diagSvc, nil, nil)

	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Chromatograms: chromSvc,
		Diagnosis:     diagSvc,
		Reports:       repSvc,
	})

	csvData := []byte("time_s,response\n0,0\n1,0\n2,0\n3,1\n4,5\n5,10\n6,5\n7,1\n8,0\n9,0\n10,0\n")
	metaUnan, _ := chromSvc.ImportCSV(context.Background(), "unan.csv", csvData)
	metaAn, _ := chromSvc.ImportCSV(context.Background(), "an.csv", csvData)
	_, _ = chromSvc.AnalyzePeaks(context.Background(), metaAn.ID)

	// 1. Unanalyzed chromatogram -> 404 PEAKS_NOT_ANALYZED
	recUnan := httptest.NewRecorder()
	h.ServeHTTP(recUnan, httptest.NewRequest(http.MethodPost, "/api/v1/reports", bytes.NewReader([]byte(`{"chromatogram_id":"`+metaUnan.ID+`"}`))))
	if recUnan.Code != http.StatusNotFound || !bytes.Contains(recUnan.Body.Bytes(), []byte("PEAKS_NOT_ANALYZED")) {
		t.Fatalf("expected 404 PEAKS_NOT_ANALYZED, got %d body=%s", recUnan.Code, recUnan.Body.String())
	}

	// 2. Create report -> 201
	recCreate := httptest.NewRecorder()
	h.ServeHTTP(recCreate, httptest.NewRequest(http.MethodPost, "/api/v1/reports", bytes.NewReader([]byte(`{"chromatogram_id":"`+metaAn.ID+`"}`))))
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 for create report, got %d body=%s", recCreate.Code, recCreate.Body.String())
	}
	var env struct {
		OK   bool                 `json:"ok"`
		Data report.ReportSummary `json:"data"`
	}
	_ = json.Unmarshal(recCreate.Body.Bytes(), &env)
	rid := env.Data.ID

	// 3. GET detail -> 200; download md & html -> 200; bad format -> 400
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/api/v1/reports/"+rid, nil))
	if recGet.Code != http.StatusOK || !bytes.Contains(recGet.Body.Bytes(), []byte("content_md")) {
		t.Fatalf("expected 200 report detail, got %d", recGet.Code)
	}
	recDlHTML := httptest.NewRecorder()
	h.ServeHTTP(recDlHTML, httptest.NewRequest(http.MethodGet, "/api/v1/reports/"+rid+"/download?format=html", nil))
	if recDlHTML.Code != http.StatusOK || !bytes.Contains(recDlHTML.Body.Bytes(), []byte("<html")) {
		t.Fatalf("expected 200 html download, got %d", recDlHTML.Code)
	}
	recDlBad := httptest.NewRecorder()
	h.ServeHTTP(recDlBad, httptest.NewRequest(http.MethodGet, "/api/v1/reports/"+rid+"/download?format=pdf", nil))
	if recDlBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid format, got %d", recDlBad.Code)
	}

	// 4. DELETE -> 200, second DELETE -> 404; P5.2 report endpoint untouched
	recDel := httptest.NewRecorder()
	h.ServeHTTP(recDel, httptest.NewRequest(http.MethodDelete, "/api/v1/reports/"+rid, nil))
	if recDel.Code != http.StatusOK {
		t.Fatalf("expected 200 delete report, got %d", recDel.Code)
	}
	recDel2 := httptest.NewRecorder()
	h.ServeHTTP(recDel2, httptest.NewRequest(http.MethodDelete, "/api/v1/reports/"+rid, nil))
	if recDel2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on duplicate delete, got %d", recDel2.Code)
	}
	recP52 := httptest.NewRecorder()
	h.ServeHTTP(recP52, httptest.NewRequest(http.MethodGet, "/api/v1/data/chromatograms/"+metaAn.ID+"/report", nil))
	if recP52.Code != http.StatusOK {
		t.Fatalf("expected P5.2 report endpoint intact (200), got %d", recP52.Code)
	}
}

type memTeachingRepo struct {
	records []teaching.ProgressRecord
}

func (m *memTeachingRepo) RecordProgress(_ context.Context, rec teaching.ProgressRecord) error {
	m.records = append(m.records, rec)
	return nil
}

func (m *memTeachingRepo) ListLatestProgress(_ context.Context) (map[string]teaching.ProgressRecord, error) {
	out := make(map[string]teaching.ProgressRecord)
	for _, r := range m.records {
		out[r.LabID] = r
	}
	return out, nil
}

func TestTeachingEndpoints(t *testing.T) {
	teachSvc := teaching.NewService(&memTeachingRepo{})
	h := NewRouter("0.1.0", &fakeEngine{}, ServerOptions{
		Teaching: teachSvc,
	})

	// 1. GET /api/v1/teaching/labs -> 200 with 6 labs
	recLabs := httptest.NewRecorder()
	h.ServeHTTP(recLabs, httptest.NewRequest(http.MethodGet, "/api/v1/teaching/labs", nil))
	if recLabs.Code != http.StatusOK || !bytes.Contains(recLabs.Body.Bytes(), []byte("t1-1-dead-time")) || !bytes.Contains(recLabs.Body.Bytes(), []byte("t1-6-pressure-correction")) {
		t.Fatalf("expected 200 with 6 labs, got %d body=%s", recLabs.Code, recLabs.Body.String())
	}

	// 2. POST /api/v1/teaching/progress unknown lab -> 404; invalid status -> 400
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, httptest.NewRequest(http.MethodPost, "/api/v1/teaching/progress", bytes.NewReader([]byte(`{"lab_id":"t1-99","status":"started"}`))))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown lab_id, got %d", rec404.Code)
	}
	rec400 := httptest.NewRecorder()
	h.ServeHTTP(rec400, httptest.NewRequest(http.MethodPost, "/api/v1/teaching/progress", bytes.NewReader([]byte(`{"lab_id":"t1-1-dead-time","status":"passed"}`))))
	if rec400.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid status, got %d", rec400.Code)
	}

	// 3. POST valid progress -> 201, then GET progress -> 200
	rec201 := httptest.NewRecorder()
	h.ServeHTTP(rec201, httptest.NewRequest(http.MethodPost, "/api/v1/teaching/progress", bytes.NewReader([]byte(`{"lab_id":"t1-1-dead-time","status":"completed"}`))))
	if rec201.Code != http.StatusCreated {
		t.Fatalf("expected 201 for record progress, got %d body=%s", rec201.Code, rec201.Body.String())
	}
	recProg := httptest.NewRecorder()
	h.ServeHTTP(recProg, httptest.NewRequest(http.MethodGet, "/api/v1/teaching/progress", nil))
	if recProg.Code != http.StatusOK || !bytes.Contains(recProg.Body.Bytes(), []byte(`"completed"`)) || !bytes.Contains(recProg.Body.Bytes(), []byte(`"not_started"`)) {
		t.Fatalf("expected 200 progress with completed & not_started, got %d body=%s", recProg.Code, recProg.Body.String())
	}
}
