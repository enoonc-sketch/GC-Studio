package chromatogram

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func openTestSQLite(t *testing.T) *sql.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test_p52.db")
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ddl := `
CREATE TABLE imported_chromatograms (
	id TEXT PRIMARY KEY,
	filename TEXT NOT NULL,
	imported_at TEXT NOT NULL,
	n_points INTEGER NOT NULL,
	time_min_s REAL NOT NULL,
	time_max_s REAL NOT NULL,
	analyzed_at TEXT
);
CREATE TABLE chromatogram_samples (
	chromatogram_id TEXT NOT NULL REFERENCES imported_chromatograms(id) ON DELETE CASCADE,
	seq INTEGER NOT NULL,
	t_s REAL NOT NULL,
	response REAL NOT NULL,
	PRIMARY KEY (chromatogram_id, seq)
);
CREATE TABLE chromatogram_peaks (
	id TEXT PRIMARY KEY,
	chromatogram_id TEXT NOT NULL REFERENCES imported_chromatograms(id) ON DELETE CASCADE,
	peak_index INTEGER NOT NULL,
	t_r_s REAL NOT NULL,
	start_time_s REAL NOT NULL,
	end_time_s REAL NOT NULL,
	peak_height REAL NOT NULL,
	peak_area REAL NOT NULL,
	peak_width_half_s REAL NOT NULL,
	asymmetry_factor_as REAL NOT NULL,
	overlapped INTEGER NOT NULL,
	noise_sigma REAL NOT NULL,
	analyzed_at TEXT NOT NULL
);
CREATE TABLE peak_comparisons (
	id TEXT PRIMARY KEY,
	chromatogram_id TEXT NOT NULL REFERENCES imported_chromatograms(id) ON DELETE CASCADE,
	created_at TEXT NOT NULL,
	tolerance_s REAL NOT NULL,
	n_measured INTEGER NOT NULL,
	n_simulated INTEGER NOT NULL,
	n_matched INTEGER NOT NULL,
	n_missing INTEGER NOT NULL,
	n_extra INTEGER NOT NULL,
	mean_abs_dtr_pct REAL NOT NULL,
	max_abs_dtr_pct REAL NOT NULL,
	mean_abs_darea_pct REAL NOT NULL,
	note TEXT NOT NULL DEFAULT ''
);
CREATE TABLE comparison_matches (
	id TEXT PRIMARY KEY,
	comparison_id TEXT NOT NULL REFERENCES peak_comparisons(id) ON DELETE CASCADE,
	match_order INTEGER NOT NULL,
	status TEXT NOT NULL,
	measured_peak_id TEXT,
	simulated_component TEXT,
	measured_tr_s REAL,
	simulated_tr_s REAL,
	measured_height REAL,
	simulated_height REAL,
	measured_area REAL,
	simulated_area REAL,
	measured_wh_s REAL,
	simulated_wh_s REAL,
	dtr_s REAL,
	dtr_pct REAL,
	darea_pct REAL,
	dheight_pct REAL,
	dwh_pct REAL
);`
	if _, err := db.Exec(ddl); err != nil {
		t.Fatalf("create tables failed: %v", err)
	}
	return db
}

func openSingleConnTestSQLite(t *testing.T) *sql.DB {
	db := openTestSQLite(t)
	db.SetMaxOpenConns(1)
	return db
}

func buildSingleGaussianCSV(amp, sigma, tr, dt float64, steps int, withBOM bool) string {
	var sb strings.Builder
	if withBOM {
		// Include UTF-8 BOM to verify BOM stripping in CSV parser.
		sb.WriteString("\xef\xbb\xbf# synthetic single gaussian\n")
	}
	sb.WriteString("time_s,response\n")
	for step := 0; step <= steps; step++ {
		ts := float64(step) * dt
		y := amp * math.Exp(-0.5*math.Pow((ts-tr)/sigma, 2.0))
		sb.WriteString(fmt.Sprintf("%.6f,%.12f\n", ts, y))
	}
	return sb.String()
}

// Reference Case 1: Single Gaussian peak with known A=50.0, sigma=2.0 s, tR=60.0 s.
// Analytical area = A * sigma * sqrt(2*pi) = 50.0 * 2.0 * sqrt(2*pi) = 250.66282746310005.
func TestSingleGaussianReferenceCase(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewSQLiteRepository(openTestSQLite(t)))

	const amp = 50.0
	const sigma = 2.0
	const tr = 60.0
	wantArea := amp * sigma * math.Sqrt(2.0*math.Pi)

	meta, err := svc.ImportCSV(ctx, "single_gauss.csv", []byte(buildSingleGaussianCSV(amp, sigma, tr, 0.05, 2400, true)))
	if err != nil {
		t.Fatalf("ImportCSV failed: %v", err)
	}
	res, err := svc.AnalyzePeaks(ctx, meta.ID)
	if err != nil {
		t.Fatalf("AnalyzePeaks failed: %v", err)
	}
	if res.PeakCount != 1 {
		t.Fatalf("expected 1 peak, got %d", res.PeakCount)
	}
	pk := res.Peaks[0]
	if math.Abs(pk.TRs-tr) > 0.05 {
		t.Fatalf("tR mismatch: got=%v want=%v", pk.TRs, tr)
	}
	if math.Abs(pk.PeakHeight-amp)/amp > 1e-3 {
		t.Fatalf("peak height mismatch: got=%v want=%v", pk.PeakHeight, amp)
	}
	if math.Abs(pk.PeakArea-wantArea)/wantArea > 2e-3 {
		t.Fatalf("peak area mismatch: got=%v want=%v", pk.PeakArea, wantArea)
	}
	wantWh := 2.3548200450309493 * sigma
	if math.Abs(pk.PeakWidthHalfS-wantWh)/wantWh > 5e-3 {
		t.Fatalf("wh mismatch: got=%v want=%v", pk.PeakWidthHalfS, wantWh)
	}
}

// Reference Case 2: Two well-separated Gaussian peaks (A1=20, sigma1=1.5, tR1=40; A2=40, sigma2=2.0, tR2=95).
func TestTwoSeparatedGaussiansReferenceCase(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewSQLiteRepository(openTestSQLite(t)))

	a1, s1, tr1 := 20.0, 1.5, 40.0
	a2, s2, tr2 := 40.0, 2.0, 95.0
	wantArea1 := a1 * s1 * math.Sqrt(2.0*math.Pi)
	wantArea2 := a2 * s2 * math.Sqrt(2.0*math.Pi)

	var sb strings.Builder
	sb.WriteString("time;signal\n")
	dt := 0.05
	for step := 0; step <= 2600; step++ {
		ts := float64(step) * dt
		y1 := a1 * math.Exp(-0.5*math.Pow((ts-tr1)/s1, 2.0))
		y2 := a2 * math.Exp(-0.5*math.Pow((ts-tr2)/s2, 2.0))
		sb.WriteString(fmt.Sprintf("%.6f;%.12f\n", ts, y1+y2))
	}

	meta, err := svc.ImportCSV(ctx, "two_peaks.csv", []byte(sb.String()))
	if err != nil {
		t.Fatalf("ImportCSV failed: %v", err)
	}
	res, err := svc.AnalyzePeaks(ctx, meta.ID)
	if err != nil {
		t.Fatalf("AnalyzePeaks failed: %v", err)
	}
	if res.PeakCount != 2 {
		t.Fatalf("expected 2 peaks, got %d", res.PeakCount)
	}
	if math.Abs(res.Peaks[0].TRs-tr1) > dt || math.Abs(res.Peaks[0].PeakArea-wantArea1)/wantArea1 > 2e-3 {
		t.Fatalf("peak 1 mismatch: %+v wantArea=%v", res.Peaks[0], wantArea1)
	}
	if math.Abs(res.Peaks[1].TRs-tr2) > dt || math.Abs(res.Peaks[1].PeakArea-wantArea2)/wantArea2 > 2e-3 {
		t.Fatalf("peak 2 mismatch: %+v wantArea=%v", res.Peaks[1], wantArea2)
	}
}

func TestManyPeaksIDUniquenessAt100Plus(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewSQLiteRepository(openTestSQLite(t)))

	// Construct 105 well-spaced Gaussian peaks (dt = 0.5 s, spacing = 10.0 s) so baseline
	// points dominate first-difference MAD and all 105 peaks pass detection with unique IDs.
	const peakCount = 105
	const amp = 25.0
	const sigma = 0.8
	const dt = 0.5
	const spacing = 10.0
	totalSteps := int(math.Ceil((float64(peakCount)*spacing + 10.0) / dt))

	var sb strings.Builder
	sb.WriteString("time_s,response\n")
	for step := 0; step <= totalSteps; step++ {
		ts := float64(step) * dt
		y := 0.0
		for p := 0; p < peakCount; p++ {
			center := 10.0 + float64(p)*spacing
			if math.Abs(ts-center) <= 4.0*sigma {
				y += amp * math.Exp(-0.5*math.Pow((ts-center)/sigma, 2.0))
			}
		}
		sb.WriteString(fmt.Sprintf("%.3f,%.8f\n", ts, y))
	}

	meta, err := svc.ImportCSV(ctx, "many_peaks.csv", []byte(sb.String()))
	if err != nil {
		t.Fatalf("ImportCSV failed: %v", err)
	}
	res, err := svc.AnalyzePeaks(ctx, meta.ID)
	if err != nil {
		t.Fatalf("AnalyzePeaks for %d peaks failed: %v", peakCount, err)
	}
	if res.PeakCount != peakCount {
		t.Fatalf("expected %d peaks, got %d", peakCount, res.PeakCount)
	}
	seen := make(map[string]struct{}, len(res.Peaks))
	for _, pk := range res.Peaks {
		if _, dup := seen[pk.ID]; dup {
			t.Fatalf("duplicate peak ID detected: %s", pk.ID)
		}
		seen[pk.ID] = struct{}{}
	}
}

func TestCSVBoundariesFlatBaselineAndRollback(t *testing.T) {
	ctx := context.Background()
	db := openTestSQLite(t)
	repo := NewSQLiteRepository(db)
	svc := NewService(repo)

	assertImportFail := func(name, fname, content, kw string) {
		t.Helper()
		_, err := svc.ImportCSV(ctx, fname, []byte(content))
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("[%s] expected ErrInvalidInput, got %v", name, err)
		}
		if !strings.Contains(err.Error(), kw) {
			t.Fatalf("[%s] expected reason/range keyword %q in %q", name, kw, err.Error())
		}
	}

	assertImportFail("empty_file", "empty.csv", "", "至少包含表头与 2 个有效采样点")
	assertImportFail("bad_header", "bad_hdr.csv", "x_col,y_col\n0,1\n1,2\n", "time_s 或 time")
	assertImportFail("non_monotonic_time", "dup_t.csv", "time_s,response\n1.0,5.0\n1.0,6.0\n", "严格大于前一点")
	assertImportFail("single_point", "one_pt.csv", "time_s,response\n1.0,5.0\n", "至少 2 个时间严格递增")
	assertImportFail("nan_value", "nan.csv", "time_s,response\n0.0,1.0\n1.0,NaN\n", "有限十进制浮点数")

	// Verify failed import leaves zero rows in imported_chromatograms
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM imported_chromatograms`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("expected 0 rows after failed imports, got count=%d err=%v", count, err)
	}

	// Oversized file (> 10 MB) rejected
	huge := strings.Repeat("1.0,2.0\n", int(MaxCSVFileBytes/8)+10)
	if _, err := svc.ImportCSV(ctx, "huge.csv", []byte("time_s,response\n"+huge)); !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "10 MB") {
		t.Fatalf("expected 10 MB limit rejection, got %v", err)
	}

	// Flat baseline (zero peaks): after analyze, GET /peaks returns 200 with empty slice []
	flatMeta, err := svc.ImportCSV(ctx, "flat.csv", []byte("time_s,response\n0.0,1.0\n1.0,1.0\n2.0,1.0\n3.0,1.0\n"))
	if err != nil {
		t.Fatalf("flat import failed: %v", err)
	}
	flatRes, err := svc.AnalyzePeaks(ctx, flatMeta.ID)
	if err != nil || flatRes.PeakCount != 0 || flatRes.Peaks == nil || len(flatRes.Peaks) != 0 {
		t.Fatalf("expected empty non-nil peaks slice on flat trace, got %+v err=%v", flatRes, err)
	}
	gotFlatPeaks, err := svc.GetPeaks(ctx, flatMeta.ID)
	if err != nil {
		t.Fatalf("GetPeaks after flat analyze should succeed with empty list, got err=%v", err)
	}
	if gotFlatPeaks.PeakCount != 0 || gotFlatPeaks.Peaks == nil || len(gotFlatPeaks.Peaks) != 0 {
		t.Fatalf("expected empty peaks list on GetPeaks after analyze, got %+v", gotFlatPeaks)
	}

	// Querying peaks before analyze returns ErrPeakNotAnalyzed
	unAnalyzedMeta, err := svc.ImportCSV(ctx, "unanalyzed.csv", []byte("time_s,response\n0.0,0.0\n1.0,1.0\n2.0,0.0\n"))
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}
	if _, err := svc.GetPeaks(ctx, unAnalyzedMeta.ID); !errors.Is(err, ErrPeakNotAnalyzed) {
		t.Fatalf("expected ErrPeakNotAnalyzed, got %v", err)
	}
}

func TestComparisonReferenceCasesBoundariesAndSingleConnNoDeadlock(t *testing.T) {
	baseCtx := context.Background()
	db := openSingleConnTestSQLite(t)
	repo := NewSQLiteRepository(db)
	svc := NewService(repo)

	meta, err := svc.ImportCSV(baseCtx, "cmp_ref.csv", []byte(buildSingleGaussianCSV(50.0, 2.0, 60.0, 0.05, 2400, false)))
	if err != nil {
		t.Fatalf("ImportCSV failed: %v", err)
	}

	// Unanalyzed -> ErrPeakNotAnalyzed
	if _, err := svc.ComparePeaks(baseCtx, meta.ID, ComparePeaksRequest{SimulatedPeaks: []SimulatedPeakInput{}}); !errors.Is(err, ErrPeakNotAnalyzed) {
		t.Fatalf("expected ErrPeakNotAnalyzed before analyze, got %v", err)
	}

	anRes, err := svc.AnalyzePeaks(baseCtx, meta.ID)
	if err != nil || anRes.PeakCount != 1 {
		t.Fatalf("AnalyzePeaks failed: %+v err=%v", anRes, err)
	}
	mp := anRes.Peaks[0]

	// Case (a): exact match -> all deltas = 0, n_matched = 1
	tol2 := 2.0
	exactRes, err := svc.ComparePeaks(baseCtx, meta.ID, ComparePeaksRequest{
		ToleranceS: &tol2,
		SimulatedPeaks: []SimulatedPeakInput{
			{Component: "C1", TrS: mp.TRs, Height: mp.PeakHeight, Area: mp.PeakArea, WhS: mp.PeakWidthHalfS},
		},
	})
	if err != nil {
		t.Fatalf("exact comparison failed: %v", err)
	}
	if exactRes.NMatched != 1 || exactRes.MeanAbsDtRPct != 0 || exactRes.MaxAbsDtRPct != 0 || exactRes.MeanAbsDAreaPct != 0 {
		t.Fatalf("expected zero deltas on exact match, got %+v", exactRes)
	}

	// Case (b): known time shift (+1.5 s) and +10% area scaling within tolerance 2.0 s
	shiftS := 1.5
	simShiftTr := mp.TRs + shiftS
	simShiftArea := mp.PeakArea * 1.10
	shiftRes, err := svc.ComparePeaks(baseCtx, meta.ID, ComparePeaksRequest{
		ToleranceS: &tol2,
		SimulatedPeaks: []SimulatedPeakInput{
			{Component: "C1", TrS: simShiftTr, Height: mp.PeakHeight, Area: simShiftArea, WhS: mp.PeakWidthHalfS},
		},
	})
	if err != nil {
		t.Fatalf("shifted comparison failed: %v", err)
	}
	m0 := shiftRes.Matches[0]
	if math.Abs(*m0.DtRS-shiftS) > 1e-12 {
		t.Fatalf("expected dtR_s=%v, got %v", shiftS, *m0.DtRS)
	}
	wantDtPct := (shiftS / mp.TRs) * 100.0
	if math.Abs(*m0.DtRPct-wantDtPct) > 1e-12 {
		t.Fatalf("expected dtR_pct=%v, got %v", wantDtPct, *m0.DtRPct)
	}
	if math.Abs(*m0.DAreaPct-10.0) > 1e-12 {
		t.Fatalf("expected darea_pct=10.0, got %v", *m0.DAreaPct)
	}

	// Empty simulated_peaks -> all measured missing
	emptySimRes, err := svc.ComparePeaks(baseCtx, meta.ID, ComparePeaksRequest{SimulatedPeaks: []SimulatedPeakInput{}})
	if err != nil || emptySimRes.NMissing != 1 || emptySimRes.NMatched != 0 {
		t.Fatalf("expected 1 missing on empty simulated_peaks, got %+v err=%v", emptySimRes, err)
	}

	// One-to-many competition: two simulated peaks near mp.TRs -> closer matches, farther becomes extra
	nearS := SimulatedPeakInput{Component: "Near", TrS: mp.TRs + 0.2, Height: mp.PeakHeight, Area: mp.PeakArea, WhS: mp.PeakWidthHalfS}
	farS := SimulatedPeakInput{Component: "Far", TrS: mp.TRs + 0.8, Height: mp.PeakHeight, Area: mp.PeakArea, WhS: mp.PeakWidthHalfS}
	compRes, err := svc.ComparePeaks(baseCtx, meta.ID, ComparePeaksRequest{
		ToleranceS:     &tol2,
		SimulatedPeaks: []SimulatedPeakInput{farS, nearS},
	})
	if err != nil || compRes.NMatched != 1 || compRes.NExtra != 1 {
		t.Fatalf("expected 1 matched and 1 extra in competition, got %+v err=%v", compRes, err)
	}

	// Tolerance exact boundary vs slightly over (on a separate chromatogram so latest comparison on meta.ID keeps n_matched > 0)
	exactTol := 0.5
	bPass, err := svc.ComparePeaks(baseCtx, meta.ID, ComparePeaksRequest{
		ToleranceS:     &exactTol,
		SimulatedPeaks: []SimulatedPeakInput{{Component: "Edge", TrS: mp.TRs + 0.5, Height: mp.PeakHeight, Area: mp.PeakArea, WhS: mp.PeakWidthHalfS}},
	})
	if err != nil || bPass.NMatched != 1 {
		t.Fatalf("expected exact tolerance match, got %+v err=%v", bPass, err)
	}

	edgeMeta, err := svc.ImportCSV(baseCtx, "tol_edge.csv", []byte(buildSingleGaussianCSV(50.0, 2.0, 60.0, 0.05, 2400, false)))
	if err != nil {
		t.Fatalf("ImportCSV tol_edge failed: %v", err)
	}
	edgeAn, err := svc.AnalyzePeaks(baseCtx, edgeMeta.ID)
	if err != nil {
		t.Fatalf("AnalyzePeaks tol_edge failed: %v", err)
	}
	bFail, err := svc.ComparePeaks(baseCtx, edgeMeta.ID, ComparePeaksRequest{
		ToleranceS:     &exactTol,
		SimulatedPeaks: []SimulatedPeakInput{{Component: "Over", TrS: edgeAn.Peaks[0].TRs + 0.5001, Height: edgeAn.Peaks[0].PeakHeight, Area: edgeAn.Peaks[0].PeakArea, WhS: edgeAn.Peaks[0].PeakWidthHalfS}},
	})
	if err != nil || bFail.NMatched != 0 || bFail.NMissing != 1 || bFail.NExtra != 1 {
		t.Fatalf("expected slightly over tolerance not to match, got %+v err=%v", bFail, err)
	}

	// NaN in simulated peak -> 400 with reason
	_, err = svc.ComparePeaks(baseCtx, meta.ID, ComparePeaksRequest{
		SimulatedPeaks: []SimulatedPeakInput{{Component: "Bad", TrS: math.NaN(), Height: 1, Area: 1, WhS: 1}},
	})
	if !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), "NaN") {
		t.Fatalf("expected ErrInvalidInput for NaN simulated peak, got %v", err)
	}

	// > 1000 simulated peaks -> 400
	tooMany := make([]SimulatedPeakInput, MaxSimulatedPeaks+1)
	for i := range tooMany {
		tooMany[i] = SimulatedPeakInput{Component: "P", TrS: 10, Height: 1, Area: 1, WhS: 1}
	}
	if _, err := svc.ComparePeaks(baseCtx, meta.ID, ComparePeaksRequest{SimulatedPeaks: tooMany}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for >1000 peaks, got %v", err)
	}

	// Single-connection regression check: ListComparisons & ExportReportMarkdown must finish promptly with >=1 comparison
	tCtx, cancel := context.WithTimeout(baseCtx, 3*time.Second)
	defer cancel()
	list, err := svc.ListComparisons(tCtx, meta.ID)
	if err != nil || len(list) == 0 {
		t.Fatalf("ListComparisons under single-conn failed or timed out: len=%d err=%v", len(list), err)
	}
	rep, err := svc.ExportReportMarkdown(tCtx, meta.ID)
	if err != nil || !strings.Contains(rep, "| 状态 |") || !strings.Contains(rep, "Missing 列表") || !strings.Contains(rep, "Extra 列表") {
		t.Fatalf("ExportReportMarkdown with comparison under single-conn failed or timed out: err=%v", err)
	}
}

func TestMarkdownReportExportStates(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewSQLiteRepository(openTestSQLite(t)))

	// 1. Unanalyzed chromatogram report
	rawMeta, err := svc.ImportCSV(ctx, "raw_only.csv", []byte("time_s,response\n0.0,0.0\n1.0,1.0\n2.0,0.0\n"))
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}
	rawRep, err := svc.ExportReportMarkdown(ctx, rawMeta.ID)
	if err != nil {
		t.Fatalf("ExportReportMarkdown unanalyzed failed: %v", err)
	}
	if !strings.Contains(rawRep, "尚未执行峰分析") || !strings.Contains(rawRep, "未做实测对比") {
		t.Fatalf("unexpected unanalyzed report content:\n%s", rawRep)
	}

	// 2. Analyzed single Gaussian without comparison
	meta, err := svc.ImportCSV(ctx, "single_gauss.csv", []byte(buildSingleGaussianCSV(50.0, 2.0, 60.0, 0.05, 2400, false)))
	if err != nil {
		t.Fatalf("import failed: %v", err)
	}
	an, err := svc.AnalyzePeaks(ctx, meta.ID)
	if err != nil {
		t.Fatalf("analyze failed: %v", err)
	}
	noCmpRep, err := svc.ExportReportMarkdown(ctx, meta.ID)
	if err != nil {
		t.Fatalf("ExportReportMarkdown no-comp failed: %v", err)
	}
	if !strings.Contains(noCmpRep, "60.000") || !strings.Contains(noCmpRep, fmt.Sprintf("%.6g", an.Peaks[0].PeakArea)) {
		t.Fatalf("expected peak metrics in report:\n%s", noCmpRep)
	}
	if !strings.Contains(noCmpRep, "未做实测对比") || strings.Contains(noCmpRep, "| 状态 |") {
		t.Fatalf("expected '未做实测对比' and no match table when uncompared:\n%s", noCmpRep)
	}

	// 3. With comparison -> includes match table and summary numbers
	if _, err := svc.ComparePeaks(ctx, meta.ID, ComparePeaksRequest{
		SimulatedPeaks: []SimulatedPeakInput{
			{Component: "PeakA", TrS: an.Peaks[0].TRs, Height: an.Peaks[0].PeakHeight, Area: an.Peaks[0].PeakArea, WhS: an.Peaks[0].PeakWidthHalfS},
		},
	}); err != nil {
		t.Fatalf("ComparePeaks failed: %v", err)
	}
	withCmpRep, err := svc.ExportReportMarkdown(ctx, meta.ID)
	if err != nil {
		t.Fatalf("ExportReportMarkdown with-comp failed: %v", err)
	}
	if !strings.Contains(withCmpRep, "| 状态 |") || !strings.Contains(withCmpRep, "PeakA") {
		t.Fatalf("expected match table and component in report:\n%s", withCmpRep)
	}
}
