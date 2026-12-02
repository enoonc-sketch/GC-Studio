package report

import (
	"errors"
	"fmt"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/chromatogram"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/diagnosis"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/instrument"
)

const (
	KindComprehensive = "comprehensive"
	FormatMarkdown    = "md"
	FormatHTML        = "html"
)

var (
	ErrInvalidInput = errors.New("报告请求参数无效")
	ErrNotFound     = errors.New("报告或关联数据不存在")
)

func invalidFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrInvalidInput, detail, why, validRange)
}

// CreateReportRequest is the payload for POST /api/v1/reports.
type CreateReportRequest struct {
	ChromatogramID      string                       `json:"chromatogram_id"`
	Title               string                       `json:"title,omitempty"`
	RunID               string                       `json:"run_id,omitempty"`
	ComparisonID        string                       `json:"comparison_id,omitempty"`
	BlankChromatogramID string                       `json:"blank_chromatogram_id,omitempty"`
	ExperimentID        string                       `json:"experiment_id,omitempty"`
	SimulationRunID     string                       `json:"simulation_run_id,omitempty"`
	Simulation          []diagnosis.SimulatedPeakRef `json:"simulation,omitempty"`
}

// ReportSources records all source IDs used to assemble a report for traceability.
type ReportSources struct {
	ChromatogramID      string `json:"chromatogram_id"`
	RunID               string `json:"run_id,omitempty"`
	ComparisonID        string `json:"comparison_id,omitempty"`
	BlankChromatogramID string `json:"blank_chromatogram_id,omitempty"`
	ExperimentID        string `json:"experiment_id,omitempty"`
	SimulationRunID     string `json:"simulation_run_id,omitempty"`
}

// ConditionsSection holds P4 experimental/program conditions when available.
type ConditionsSection struct {
	SourceLabel string      `json:"source_label"`
	SummaryRows [][2]string `json:"summary_rows"`
}

// SimPeakRow holds one simulated peak entry from P4.3/P4.4.
type SimPeakRow struct {
	Name             string  `json:"name"`
	RetentionTimeS   float64 `json:"retention_time_s"`
	PeakHeightSignal float64 `json:"peak_height_signal"`
	IntegratedArea   float64 `json:"integrated_area"`
	PeakWidthHalfS   float64 `json:"peak_width_half_s"`
	Resolution       float64 `json:"resolution,omitempty"`
}

// SimulationSection holds P4.3/P4.4 simulated peak table results when available.
type SimulationSection struct {
	SourceLabel string       `json:"source_label"`
	Peaks       []SimPeakRow `json:"peaks"`
}

// MeasuredSection holds P5.1 analyzed chromatogram peaks and baseline noise.
type MeasuredSection struct {
	ChromatogramID string                    `json:"chromatogram_id"`
	Filename       string                    `json:"filename"`
	SampleCount    int                       `json:"sample_count"`
	DurationS      float64                   `json:"duration_s"`
	NoiseSigma     float64                   `json:"noise_sigma"`
	Peaks          []chromatogram.PeakRecord `json:"peaks"`
}

// ComparisonPairRow holds one matched/unmatched pair from P5.2 comparison.
type ComparisonPairRow struct {
	ComponentName string  `json:"component_name"`
	SimulatedTRs  float64 `json:"simulated_tr_s"`
	MeasuredTRs   float64 `json:"measured_tr_s"`
	DeltaTRPct    float64 `json:"delta_tr_pct"`
	SimulatedArea float64 `json:"simulated_area"`
	MeasuredArea  float64 `json:"measured_area"`
	DeltaAreaPct  float64 `json:"delta_area_pct"`
	Matched       bool    `json:"matched"`
}

// ComparisonSection holds P5.2 comparison metrics when available.
type ComparisonSection struct {
	ComparisonID string              `json:"comparison_id"`
	MatchedCount int                 `json:"matched_count"`
	Pairs        []ComparisonPairRow `json:"pairs"`
}

// InstrumentRunSection holds P6 run record metrics, status, and events when available.
type InstrumentRunSection struct {
	RunID        string                     `json:"run_id"`
	InstrumentID string                     `json:"instrument_id"`
	Status       string                     `json:"status"`
	Metrics      instrument.TrackingMetrics `json:"metrics"`
	Events       []instrument.RunEvent      `json:"events"`
}

// Report is the single canonical data model rendered into both Markdown and HTML.
type Report struct {
	Title           string                    `json:"title"`
	GeneratedAt     string                    `json:"generated_at"`
	SoftwareVersion string                    `json:"software_version"`
	Kind            string                    `json:"kind"`
	Sources         ReportSources             `json:"sources"`
	Conditions      *ConditionsSection        `json:"conditions,omitempty"`
	Simulation      *SimulationSection        `json:"simulation,omitempty"`
	Measured        MeasuredSection           `json:"measured"`
	Comparison      *ComparisonSection        `json:"comparison,omitempty"`
	InstrumentRun   *InstrumentRunSection     `json:"instrument_run,omitempty"`
	Diagnosis       diagnosis.DiagnosisOutput `json:"diagnosis"`
	Prediction      *diagnosis.PredictOutput  `json:"prediction,omitempty"`
	HonestBoundary  []string                  `json:"honest_boundary"`
}

// ReportRecord is the SQLite persisted row in reports.
type ReportRecord struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Kind        string `json:"kind"`
	SourceJSON  string `json:"source_json"`
	ContentMD   string `json:"content_md"`
	ContentHTML string `json:"content_html"`
	CreatedAt   string `json:"created_at"`
}

// ReportSummary is returned by POST /api/v1/reports and GET /api/v1/reports.
type ReportSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Kind      string `json:"kind"`
	CreatedAt string `json:"created_at"`
}

// ReportDetail is returned by GET /api/v1/reports/{id}.
type ReportDetail struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Kind       string `json:"kind"`
	SourceJSON string `json:"source_json"`
	ContentMD  string `json:"content_md"`
	CreatedAt  string `json:"created_at"`
}
