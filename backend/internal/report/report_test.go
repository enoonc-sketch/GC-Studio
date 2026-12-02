package report

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/chromatogram"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/database"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/diagnosis"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/experiment"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/instrument"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/simulation"
	"github.com/enoonc-sketch/GC-Studio/backend/migrations"
	_ "modernc.org/sqlite"
)

type stubChromReader struct {
	detail chromatogram.ChromatogramDetail
	peaks  chromatogram.PeakAnalysisResult
	comps  []chromatogram.PeakComparisonResult
}

func (s *stubChromReader) GetChromatogram(_ context.Context, _ string) (chromatogram.ChromatogramDetail, error) {
	return s.detail, nil
}
func (s *stubChromReader) GetPeaks(_ context.Context, _ string) (chromatogram.PeakAnalysisResult, error) {
	return s.peaks, nil
}
func (s *stubChromReader) GetComparison(_ context.Context, _ string) (chromatogram.PeakComparisonResult, error) {
	if len(s.comps) == 0 {
		return chromatogram.PeakComparisonResult{}, chromatogram.ErrNotFound
	}
	return s.comps[0], nil
}
func (s *stubChromReader) ListComparisons(_ context.Context, _ string) ([]chromatogram.PeakComparisonResult, error) {
	return s.comps, nil
}

type stubRunReader struct {
	rec instrument.RunRecord
}

func (s *stubRunReader) GetRun(_ context.Context, _ string) (instrument.RunRecord, error) {
	return s.rec, nil
}

type stubDiagReader struct {
	out  diagnosis.DiagnosisOutput
	pred *diagnosis.PredictOutput
}

func (s *stubDiagReader) Analyze(_ context.Context, _ diagnosis.AnalyzeRequest) (diagnosis.DiagnosisOutput, error) {
	return s.out, nil
}
func (s *stubDiagReader) Predict(_ context.Context, _ diagnosis.AnalyzeRequest) (diagnosis.PredictOutput, error) {
	if s.pred == nil {
		return diagnosis.PredictOutput{}, diagnosis.ErrModelUnavailable
	}
	return *s.pred, nil
}

type stubExpReader struct {
	exp experiment.Experiment
}

func (s *stubExpReader) GetByID(_ context.Context, _ string) (experiment.Experiment, error) {
	return s.exp, nil
}

type stubSimRunReader struct {
	run database.SimulationRun
}

func (s *stubSimRunReader) GetRun(_ context.Context, _ string) (database.SimulationRun, error) {
	return s.run, nil
}

func strPtr(v string) *string {
	return &v
}

func fltPtr(v float64) *float64 {
	return &v
}

// TestReportAssemblyParityAndHTMLMarkdownConsistency verifies:
// 1. Every number in the report matches source interfaces bit-for-bit (0 tolerance).
// 2. Missing sections render "未提供" without fabricating numbers.
// 3. Markdown and HTML rendered from the same Report contain identical numeric tokens.
func TestReportAssemblyParityAndHTMLMarkdownConsistency(t *testing.T) {
	ctx := context.Background()
	chroms := &stubChromReader{
		detail: chromatogram.ChromatogramDetail{
			ChromatogramMeta: chromatogram.ChromatogramMeta{
				ID:       "chr-001",
				Filename: "sample_run.csv",
				NPoints:  1001,
				TimeMinS: 0.0,
				TimeMaxS: 100.0,
			},
		},
		peaks: chromatogram.PeakAnalysisResult{
			ChromatogramID: "chr-001",
			NoiseSigma:     0.0125,
			Peaks: []chromatogram.PeakRecord{
				{PeakIndex: 1, TRs: 42.375, PeakHeight: 1.85, PeakArea: 6.425, PeakWidthHalfS: 3.125, AsymmetryFactorAs: 1.15},
			},
		},
	}
	runs := &stubRunReader{
		rec: instrument.RunRecord{
			ID:           "irun-001",
			InstrumentID: "default-gc",
			Status:       instrument.StateReady,
			TempProgram:  simulation.TemperatureProgramInput{InitialTempK: 353.15, InitialHoldS: 60.0, FinalHoldS: 120.0},
			Metrics:      instrument.TrackingMetrics{MaxTempDeviationK: 0.42, RmseTempDeviationK: 0.18, SettlingTimeS: 0.0, MaxPressureDeviationPa: 125.5, RmsePressureDeviationPa: 42.25, CoolingDurationS: 35.0},
			PeaksSummary: []simulation.ProgrammedComponentResult{
				{Name: "Methane", RetentionTimeS: 42.125, PeakHeightSignal: 1.9, IntegratedArea: 6.5, PeakWidthHalfS: 3.1},
			},
		},
	}
	diag := &stubDiagReader{
		out: diagnosis.DiagnosisOutput{
			Findings: []diagnosis.Finding{
				{FaultCode: diagnosis.FaultNone, Title: "未发现异常", Severity: diagnosis.SeverityInfo, Description: "全部指标正常", Confidence: 1.0},
			},
		},
		pred: &diagnosis.PredictOutput{
			TopClass:       diagnosis.FaultNone,
			TopProbability: 0.985,
			Probabilities:  []diagnosis.ClassProbability{{FaultCode: diagnosis.FaultNone, Probability: 0.985}},
			Agreement:      diagnosis.AgreementInfo{Status: diagnosis.AgreementAgree, RuleTopFault: diagnosis.FaultNone, Note: "一致"},
		},
	}

	svc := NewService(nil, "0.1.0", chroms, runs, diag, nil, nil)
	rep, _, err := svc.AssembleReport(ctx, CreateReportRequest{
		ChromatogramID: "chr-001",
		RunID:          "irun-001",
	})
	if err != nil {
		t.Fatalf("AssembleReport failed: %v", err)
	}

	// Exact parity with source interfaces
	if rep.Measured.Peaks[0].TRs != 42.375 || rep.Measured.NoiseSigma != 0.0125 {
		t.Fatalf("measured peak parity mismatch: %+v", rep.Measured)
	}
	if rep.Simulation == nil || rep.Simulation.Peaks[0].RetentionTimeS != 42.125 {
		t.Fatalf("simulation parity mismatch: %+v", rep.Simulation)
	}
	if rep.InstrumentRun == nil || rep.InstrumentRun.Metrics.MaxPressureDeviationPa != 125.5 {
		t.Fatalf("instrument run parity mismatch: %+v", rep.InstrumentRun)
	}
	// Comparison was omitted -> must be nil (renders "未提供")
	if rep.Comparison != nil {
		t.Fatalf("expected nil comparison when omitted, got %+v", rep.Comparison)
	}

	md := RenderMarkdown(rep)
	htmlOut := RenderHTML(rep)

	if !strings.Contains(md, "未提供（未做实测对比") || !strings.Contains(htmlOut, "未提供（未做实测对比") {
		t.Fatalf("expected '未提供' notice for missing comparison section")
	}

	// Extract numeric tokens from body content (strip HTML tags first so <h2> etc. are excluded) and verify parity
	bodyIdx := strings.Index(htmlOut, "<body>")
	htmlBody := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(htmlOut[bodyIdx:], " ")
	numRe := regexp.MustCompile(`\d+(?:\.\d+)?`)
	mdNums := strings.Join(numRe.FindAllString(md, -1), ",")
	htmlNums := strings.Join(numRe.FindAllString(htmlBody, -1), ",")
	if mdNums != htmlNums {
		t.Fatalf("numeric token mismatch between Markdown and HTML:\nMD  =%s\nHTML=%s", mdNums, htmlNums)
	}
}

func TestReportSQLitePersistenceLifecycle(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "reports.db")
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	sqlBytes, err := migrations.FS.ReadFile("0009_reports.sql")
	if err != nil {
		t.Fatalf("read 0009_reports.sql failed: %v", err)
	}
	if _, err := db.Exec(string(sqlBytes)); err != nil {
		t.Fatalf("exec 0009_reports.sql failed: %v", err)
	}

	repo := NewSQLiteRepository(db)
	chroms := &stubChromReader{
		detail: chromatogram.ChromatogramDetail{
			ChromatogramMeta: chromatogram.ChromatogramMeta{
				ID:       "chr-1",
				Filename: "a.csv",
				NPoints:  10,
				TimeMinS: 0.0,
				TimeMaxS: 10.0,
			},
		},
		peaks: chromatogram.PeakAnalysisResult{ChromatogramID: "chr-1", NoiseSigma: 0.1},
	}
	svc := NewService(repo, "0.1.0", chroms, nil, nil, nil, nil)

	sum, err := svc.CreateReport(ctx, CreateReportRequest{ChromatogramID: "chr-1"})
	if err != nil || sum.ID == "" {
		t.Fatalf("CreateReport failed: %+v err=%v", sum, err)
	}

	list, err := svc.ListReports(ctx, 10, 0)
	if err != nil || len(list) != 1 || list[0].ID != sum.ID {
		t.Fatalf("ListReports mismatch: %+v err=%v", list, err)
	}

	det, err := svc.GetReport(ctx, sum.ID)
	if err != nil || det.ContentMD == "" {
		t.Fatalf("GetReport failed: %+v err=%v", det, err)
	}

	_, _, mdBytes, err := svc.GetReportDownload(ctx, sum.ID, "md")
	if err != nil || string(mdBytes) != det.ContentMD {
		t.Fatalf("download md mismatch: err=%v", err)
	}
	_, _, htmlBytes, err := svc.GetReportDownload(ctx, sum.ID, "html")
	if err != nil || !strings.Contains(string(htmlBytes), "<html") {
		t.Fatalf("download html failed: err=%v", err)
	}

	if err := svc.DeleteReport(ctx, sum.ID); err != nil {
		t.Fatalf("DeleteReport failed: %v", err)
	}
	if err := svc.DeleteReport(ctx, sum.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on duplicate delete, got %v", err)
	}
}

func TestExtractComparisonSectionRealStruct(t *testing.T) {
	comp := chromatogram.PeakComparisonResult{
		ID:             "cmp-001",
		ChromatogramID: "chr-001",
		NMeasured:      3,
		NSimulated:     2,
		NMatched:       2,
		NMissing:       1,
		Matches: []chromatogram.ComparisonMatchRecord{
			{
				ID:                 "cmp-001-m-001",
				ComparisonID:       "cmp-001",
				MatchOrder:         1,
				Status:             chromatogram.MatchStatusMatched,
				MeasuredPeakID:     strPtr("pk-1"),
				SimulatedComponent: strPtr("Methane"),
				MeasuredTrS:        fltPtr(40.0),
				SimulatedTrS:       fltPtr(40.4),
				MeasuredArea:       fltPtr(10.0),
				SimulatedArea:      fltPtr(10.5),
				DtRPct:             fltPtr(1.0),
				DAreaPct:           fltPtr(5.0),
			},
			{
				ID:                 "cmp-001-m-002",
				ComparisonID:       "cmp-001",
				MatchOrder:         2,
				Status:             chromatogram.MatchStatusMatched,
				MeasuredPeakID:     strPtr("pk-2"),
				SimulatedComponent: strPtr("Ethane"),
				MeasuredTrS:        fltPtr(80.0),
				SimulatedTrS:       fltPtr(79.2),
				MeasuredArea:       fltPtr(20.0),
				SimulatedArea:      fltPtr(19.6),
				DtRPct:             fltPtr(-1.0),
				DAreaPct:           fltPtr(-2.0),
			},
			{
				ID:             "cmp-001-m-003",
				ComparisonID:   "cmp-001",
				MatchOrder:     3,
				Status:         chromatogram.MatchStatusMissing,
				MeasuredPeakID: strPtr("pk-3"),
				MeasuredTrS:    fltPtr(120.0),
				MeasuredArea:   fltPtr(3.5),
			},
		},
	}

	sec := extractComparisonSection(comp)
	if sec == nil || sec.ComparisonID != "cmp-001" || sec.MatchedCount != 2 || len(sec.Pairs) != 3 {
		t.Fatalf("unexpected comparison section: %+v", sec)
	}
	if sec.Pairs[0].ComponentName != "Methane" || sec.Pairs[0].DeltaTRPct != 1.0 || sec.Pairs[0].DeltaAreaPct != 5.0 || !sec.Pairs[0].Matched {
		t.Fatalf("pair[0] mismatch: %+v", sec.Pairs[0])
	}
	if sec.Pairs[1].ComponentName != "Ethane" || sec.Pairs[1].DeltaTRPct != -1.0 || sec.Pairs[1].DeltaAreaPct != -2.0 || !sec.Pairs[1].Matched {
		t.Fatalf("pair[1] mismatch: %+v", sec.Pairs[1])
	}
	if sec.Pairs[2].ComponentName != "pk-3" || sec.Pairs[2].SimulatedTRs != 0 || sec.Pairs[2].DeltaTRPct != 0 || sec.Pairs[2].DeltaAreaPct != 0 || sec.Pairs[2].Matched {
		t.Fatalf("pair[2] missing row mismatch: %+v", sec.Pairs[2])
	}
}

func TestExtractConditionsFromRealExperiment(t *testing.T) {
	ctx := context.Background()
	exp := experiment.Experiment{
		ID:             "exp-001",
		Name:           "Alkane Ramp",
		ParamsSnapshot: json.RawMessage(`{"temperature_program":{"initial_temp_k":353.15,"initial_hold_s":60,"final_hold_s":120}}`),
	}
	chroms := &stubChromReader{
		detail: chromatogram.ChromatogramDetail{
			ChromatogramMeta: chromatogram.ChromatogramMeta{
				ID:       "chr-exp",
				Filename: "exp.csv",
				NPoints:  10,
				TimeMinS: 0.0,
				TimeMaxS: 10.0,
			},
		},
		peaks: chromatogram.PeakAnalysisResult{ChromatogramID: "chr-exp", NoiseSigma: 0.05},
	}
	svc := NewService(nil, "0.1.0", chroms, nil, nil, &stubExpReader{exp: exp}, nil)
	rep, _, err := svc.AssembleReport(ctx, CreateReportRequest{
		ChromatogramID: "chr-exp",
		ExperimentID:   "exp-001",
	})
	if err != nil {
		t.Fatalf("AssembleReport with experiment failed: %v", err)
	}
	if rep.Conditions == nil || len(rep.Conditions.SummaryRows) != 3 {
		t.Fatalf("expected 3 condition rows from Experiment, got %+v", rep.Conditions)
	}
	if rep.Conditions.SummaryRows[0][1] != "353.15 K" || rep.Conditions.SummaryRows[1][1] != "60 s" || rep.Conditions.SummaryRows[2][1] != "120 s" {
		t.Fatalf("unexpected experiment condition rows: %+v", rep.Conditions.SummaryRows)
	}
}

func TestExtractFromRealSimulationRun(t *testing.T) {
	ctx := context.Background()
	srun := database.SimulationRun{
		ID:            "srun-001",
		Status:        "SUCCEEDED",
		InputSnapshot: `{"temperature_program":{"initial_temp_k":373.15,"initial_hold_s":30,"final_hold_s":60}}`,
		ResultSummary: `{"detector_type":"TCD","response_unit":"mol/mol","num_points":100,"total_area":6.5,"saturated":false,"saturated_count":0,"components":[{"name":"Propane","retention_time_s":55.25,"peak_height_signal":1.25,"integrated_area":6.5,"peak_width_half_s":2.4}],"resolutions":[]}`,
	}
	chroms := &stubChromReader{
		detail: chromatogram.ChromatogramDetail{
			ChromatogramMeta: chromatogram.ChromatogramMeta{
				ID:       "chr-sim",
				Filename: "sim.csv",
				NPoints:  10,
				TimeMinS: 0.0,
				TimeMaxS: 10.0,
			},
		},
		peaks: chromatogram.PeakAnalysisResult{ChromatogramID: "chr-sim", NoiseSigma: 0.05},
	}
	svc := NewService(nil, "0.1.0", chroms, nil, nil, nil, &stubSimRunReader{run: srun})
	rep, _, err := svc.AssembleReport(ctx, CreateReportRequest{
		ChromatogramID:  "chr-sim",
		SimulationRunID: "srun-001",
	})
	if err != nil {
		t.Fatalf("AssembleReport with simulation_run failed: %v", err)
	}
	if rep.Conditions == nil || len(rep.Conditions.SummaryRows) != 3 {
		t.Fatalf("expected 3 condition rows from SimulationRun, got %+v", rep.Conditions)
	}
	if rep.Conditions.SummaryRows[0][1] != "373.15 K" || rep.Conditions.SummaryRows[1][1] != "30 s" || rep.Conditions.SummaryRows[2][1] != "60 s" {
		t.Fatalf("unexpected simulation_run condition rows: %+v", rep.Conditions.SummaryRows)
	}
	if rep.Simulation == nil || len(rep.Simulation.Peaks) != 1 {
		t.Fatalf("expected 1 peak row from SimulationRun, got %+v", rep.Simulation)
	}
	pk := rep.Simulation.Peaks[0]
	if pk.Name != "Propane" || pk.RetentionTimeS != 55.25 || pk.PeakHeightSignal != 1.25 || pk.IntegratedArea != 6.5 || pk.PeakWidthHalfS != 2.4 || pk.Resolution != 0 {
		t.Fatalf("unexpected simulation peak row: %+v", pk)
	}
}
