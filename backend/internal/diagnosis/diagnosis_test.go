package diagnosis

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/chromatogram"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/instrument"
	"github.com/enoonc-sketch/GC-Studio/backend/migrations"
	_ "modernc.org/sqlite"
)

func fptr(v float64) *float64 { return &v }

func hasFault(out DiagnosisOutput, code, wantSev string) bool {
	for _, f := range out.Findings {
		if f.FaultCode == code && (wantSev == "" || f.Severity == wantSev) {
			return true
		}
	}
	return false
}

func hasSkipped(out DiagnosisOutput, code string) bool {
	for _, s := range out.Skipped {
		if s.FaultCode == code {
			return true
		}
	}
	return false
}

// Test all 10 rules: hit, non-hit, and exact threshold boundary behavior.
func TestAllTenRulesBoundaries(t *testing.T) {
	// 1. BASELINE_DRIFT: 5.0*sigma no hit, 5.1*sigma hit
	if hasFault(Evaluate(DiagnosisInput{NoiseSigma: 1.0, BaselineDriftAbs: fptr(5.0)}), FaultBaselineDrift, "") {
		t.Fatalf("drift=5.0 sigma should not trigger")
	}
	if !hasFault(Evaluate(DiagnosisInput{NoiseSigma: 1.0, BaselineDriftAbs: fptr(5.1)}), FaultBaselineDrift, SeverityInfo) {
		t.Fatalf("drift=5.1 sigma should trigger info")
	}

	// 2. BASELINE_NOISE_HIGH: 2% no hit, 2.1% hit
	if hasFault(Evaluate(DiagnosisInput{NoiseSigma: 2.0, FullScale: 100.0}), FaultBaselineNoiseHigh, "") {
		t.Fatalf("noise=2%% should not trigger")
	}
	if !hasFault(Evaluate(DiagnosisInput{NoiseSigma: 2.1, FullScale: 100.0}), FaultBaselineNoiseHigh, SeverityWarning) {
		t.Fatalf("noise=2.1%% should trigger warning")
	}

	// 3. PEAK_TAILING: As=1.5 no hit, As=1.51 hit
	if hasFault(Evaluate(DiagnosisInput{Peaks: []chromatogram.PeakRecord{{PeakIndex: 1, AsymmetryFactorAs: 1.5}}}), FaultPeakTailing, "") {
		t.Fatalf("As=1.5 should not trigger")
	}
	if !hasFault(Evaluate(DiagnosisInput{Peaks: []chromatogram.PeakRecord{{PeakIndex: 1, AsymmetryFactorAs: 1.51}}}), FaultPeakTailing, SeverityWarning) {
		t.Fatalf("As=1.51 should trigger warning")
	}

	// 4. PEAK_FRONTING: As=0.7 no hit, As=0.69 hit
	if hasFault(Evaluate(DiagnosisInput{Peaks: []chromatogram.PeakRecord{{PeakIndex: 1, AsymmetryFactorAs: 0.7}}}), FaultPeakFronting, "") {
		t.Fatalf("As=0.7 should not trigger")
	}
	if !hasFault(Evaluate(DiagnosisInput{Peaks: []chromatogram.PeakRecord{{PeakIndex: 1, AsymmetryFactorAs: 0.69}}}), FaultPeakFronting, SeverityWarning) {
		t.Fatalf("As=0.69 should trigger warning")
	}

	// 5. PEAK_SPLIT: gap/wh < 0.5 && valley > 0.30
	if hasFault(Evaluate(DiagnosisInput{SplitGapS: fptr(1.6), SplitAvgWhS: fptr(3.0), SplitValleyRatio: fptr(0.4)}), FaultPeakSplit, "") {
		t.Fatalf("gap/wh > 0.5 should not trigger PEAK_SPLIT")
	}
	if !hasFault(Evaluate(DiagnosisInput{SplitGapS: fptr(1.0), SplitAvgWhS: fptr(3.0), SplitValleyRatio: fptr(0.45)}), FaultPeakSplit, SeverityFault) {
		t.Fatalf("PEAK_SPLIT should trigger fault")
	}

	// 6. RETENTION_SHIFT: 2.0% no hit, 2.5% hit
	if hasFault(Evaluate(DiagnosisInput{
		Peaks:      []chromatogram.PeakRecord{{PeakIndex: 1, TRs: 102.0}},
		Simulation: []SimulatedPeakRef{{Component: "C1", TrS: 100.0}},
	}), FaultRetentionShift, "") {
		t.Fatalf("2.0%% shift should not trigger")
	}
	if !hasFault(Evaluate(DiagnosisInput{
		Peaks:      []chromatogram.PeakRecord{{PeakIndex: 1, TRs: 102.5}},
		Simulation: []SimulatedPeakRef{{Component: "C1", TrS: 100.0}},
	}), FaultRetentionShift, SeverityWarning) {
		t.Fatalf("2.5%% shift should trigger warning")
	}

	// 7. RESOLUTION_LOW: Rs=1.0 no hit, Rs=0.95 warning, Rs=0.75 fault
	if hasFault(Evaluate(DiagnosisInput{ResolutionRs: fptr(1.0)}), FaultResolutionLow, "") {
		t.Fatalf("Rs=1.0 should not trigger")
	}
	if !hasFault(Evaluate(DiagnosisInput{ResolutionRs: fptr(0.95)}), FaultResolutionLow, SeverityWarning) {
		t.Fatalf("Rs=0.95 should trigger warning")
	}
	if !hasFault(Evaluate(DiagnosisInput{ResolutionRs: fptr(0.75)}), FaultResolutionLow, SeverityFault) {
		t.Fatalf("Rs=0.75 should trigger fault")
	}

	// 8. GHOST_PEAK: 6.0*sigma no hit, 6.5*sigma hit
	if hasFault(Evaluate(DiagnosisInput{HasBlank: true, BlankNoiseSigma: 1.0, BlankPeaks: []chromatogram.PeakRecord{{PeakHeight: 6.0}}}), FaultGhostPeak, "") {
		t.Fatalf("6.0*sigma blank peak should not trigger")
	}
	if !hasFault(Evaluate(DiagnosisInput{HasBlank: true, BlankNoiseSigma: 1.0, BlankPeaks: []chromatogram.PeakRecord{{PeakHeight: 6.5}}}), FaultGhostPeak, SeverityWarning) {
		t.Fatalf("6.5*sigma blank peak should trigger warning")
	}

	// 9. OVEN_UNSTABLE & 10. PRESSURE_UNSTABLE
	if hasFault(Evaluate(DiagnosisInput{RunMetrics: &instrument.TrackingMetrics{MaxTempDeviationK: 2.0, RmseTempDeviationK: 1.0, MaxPressureDeviationPa: 2000, RmsePressureDeviationPa: 1000}}), FaultOvenUnstable, "") {
		t.Fatalf("oven at exact boundary should not trigger")
	}
	if !hasFault(Evaluate(DiagnosisInput{RunMetrics: &instrument.TrackingMetrics{MaxTempDeviationK: 2.5}}), FaultOvenUnstable, SeverityWarning) {
		t.Fatalf("oven max dev 2.5 K should trigger warning")
	}
	if !hasFault(Evaluate(DiagnosisInput{RunMetrics: &instrument.TrackingMetrics{MaxPressureDeviationPa: 2500}}), FaultPressureUnstable, SeverityWarning) {
		t.Fatalf("pressure max dev 2500 Pa should trigger warning")
	}
}

func TestMissingControlsSortingAndNoFault(t *testing.T) {
	// Missing all 3 optional controls -> 4 rules skipped, no faults -> 1 info NO_FAULT
	cleanOut := Evaluate(DiagnosisInput{
		Peaks: []chromatogram.PeakRecord{{PeakIndex: 1, TRs: 60.0, AsymmetryFactorAs: 1.0, PeakWidthHalfS: 2.0}},
	})
	if len(cleanOut.Findings) != 1 || cleanOut.Findings[0].FaultCode != FaultNone || cleanOut.Findings[0].Severity != SeverityInfo {
		t.Fatalf("expected single NO_FAULT info finding, got %+v", cleanOut.Findings)
	}
	for _, code := range []string{FaultRetentionShift, FaultGhostPeak, FaultOvenUnstable, FaultPressureUnstable} {
		if !hasSkipped(cleanOut, code) {
			t.Fatalf("expected %s in skipped list, got %+v", code, cleanOut.Skipped)
		}
	}

	// Sorting: fault before warning before info
	multi := Evaluate(DiagnosisInput{
		NoiseSigma:       1.0,
		BaselineDriftAbs: fptr(6.0),                                                         // info
		Peaks:            []chromatogram.PeakRecord{{PeakIndex: 1, AsymmetryFactorAs: 1.8}}, // warning
		ResolutionRs:     fptr(0.6),                                                         // fault
	})
	if len(multi.Findings) < 3 {
		t.Fatalf("expected at least 3 findings, got %+v", multi.Findings)
	}
	if multi.Findings[0].Severity != SeverityFault || multi.Findings[1].Severity != SeverityWarning || multi.Findings[2].Severity != SeverityInfo {
		t.Fatalf("unexpected severity sort order: %+v", multi.Findings)
	}
}

func TestSeedCasesReproducibilityAndCascadeDelete(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "diag_seed.db")
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	sqlBytes, err := migrations.FS.ReadFile("0008_diagnosis_cases.sql")
	if err != nil {
		t.Fatalf("read 0008_diagnosis_cases.sql failed: %v", err)
	}
	if _, err := db.Exec(string(sqlBytes)); err != nil {
		t.Fatalf("exec 0008_diagnosis_cases.sql failed: %v", err)
	}

	repo := NewSQLiteRepository(db)
	cases, err := repo.ListCases(ctx)
	if err != nil || len(cases) != 10 {
		t.Fatalf("expected 10 seed cases, got %d err=%v", len(cases), err)
	}

	// Verify every seed case's symptom_json reproduces its fault_code and expected_severity.
	for _, c := range cases {
		if len(c.Checks) < 2 {
			t.Fatalf("case %s expected >= 2 checks, got %d", c.ID, len(c.Checks))
		}
		var sym map[string]float64
		if err := json.Unmarshal([]byte(c.SymptomJSON), &sym); err != nil {
			t.Fatalf("case %s invalid symptom_json: %v", c.ID, err)
		}
		var in DiagnosisInput
		switch c.FaultCode {
		case FaultBaselineDrift:
			in.NoiseSigma = sym["noise_sigma"]
			in.BaselineDriftAbs = fptr(sym["baseline_drift_abs"])
		case FaultBaselineNoiseHigh:
			in.NoiseSigma = sym["noise_sigma"]
			in.FullScale = sym["full_scale"]
		case FaultPeakTailing, FaultPeakFronting:
			in.Peaks = []chromatogram.PeakRecord{{PeakIndex: 1, AsymmetryFactorAs: sym["peak_as"]}}
		case FaultPeakSplit:
			in.SplitGapS = fptr(sym["split_gap_s"])
			in.SplitAvgWhS = fptr(sym["avg_wh_s"])
			in.SplitValleyRatio = fptr(sym["valley_ratio"])
		case FaultRetentionShift:
			in.Peaks = []chromatogram.PeakRecord{{PeakIndex: 1, TRs: sym["measured_tr_s"]}}
			in.Simulation = []SimulatedPeakRef{{Component: "Ref", TrS: sym["simulated_tr_s"]}}
		case FaultResolutionLow:
			in.ResolutionRs = fptr(sym["resolution_rs"])
		case FaultGhostPeak:
			in.HasBlank = true
			in.BlankNoiseSigma = sym["blank_noise_sigma"]
			in.BlankPeaks = []chromatogram.PeakRecord{{PeakHeight: sym["blank_peak_height"]}}
		case FaultOvenUnstable:
			in.RunMetrics = &instrument.TrackingMetrics{MaxTempDeviationK: sym["max_temp_dev_k"], RmseTempDeviationK: sym["rmse_temp_dev_k"]}
		case FaultPressureUnstable:
			in.RunMetrics = &instrument.TrackingMetrics{MaxPressureDeviationPa: sym["max_press_dev_pa"], RmsePressureDeviationPa: sym["rmse_press_dev_pa"]}
		}
		out := Evaluate(in)
		if !hasFault(out, c.FaultCode, c.ExpectedSeverity) {
			t.Fatalf("seed case %s (%s) did not reproduce expected severity %s; got %+v", c.ID, c.FaultCode, c.ExpectedSeverity, out.Findings)
		}
	}

	// Verify ON DELETE CASCADE removes child checks when a case is deleted.
	if _, err := db.ExecContext(ctx, `DELETE FROM diagnosis_cases WHERE id = 'case-baseline-drift'`); err != nil {
		t.Fatalf("delete case failed: %v", err)
	}
	var chkCnt int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM diagnosis_case_checks WHERE case_id = 'case-baseline-drift'`).Scan(&chkCnt); err != nil || chkCnt != 0 {
		t.Fatalf("expected 0 child checks after cascade delete, got %d err=%v", chkCnt, err)
	}
}
