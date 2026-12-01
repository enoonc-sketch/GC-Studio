package diagnosis

import (
	"errors"
	"fmt"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/chromatogram"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/instrument"
)

const (
	FaultBaselineDrift     = "BASELINE_DRIFT"
	FaultBaselineNoiseHigh = "BASELINE_NOISE_HIGH"
	FaultPeakTailing       = "PEAK_TAILING"
	FaultPeakFronting      = "PEAK_FRONTING"
	FaultPeakSplit         = "PEAK_SPLIT"
	FaultRetentionShift    = "RETENTION_SHIFT"
	FaultResolutionLow     = "RESOLUTION_LOW"
	FaultGhostPeak         = "GHOST_PEAK"
	FaultOvenUnstable      = "OVEN_UNSTABLE"
	FaultPressureUnstable  = "PRESSURE_UNSTABLE"
	FaultNone              = "NO_FAULT"

	SeverityInfo    = "info"
	SeverityWarning = "warning"
	SeverityFault   = "fault"
)

var (
	ErrInvalidInput = errors.New("诊断请求参数无效")
	ErrNotFound     = errors.New("诊断目标资源不存在")
)

func invalidFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrInvalidInput, detail, why, validRange)
}

func severityRank(sev string) int {
	switch sev {
	case SeverityFault:
		return 3
	case SeverityWarning:
		return 2
	case SeverityInfo:
		return 1
	default:
		return 0
	}
}

// SimulatedPeakRef holds a caller-supplied simulated reference peak for RETENTION_SHIFT.
type SimulatedPeakRef struct {
	Component string  `json:"component"`
	TrS       float64 `json:"tr_s"`
}

// AnalyzeRequest is the payload for POST /api/v1/diagnosis/analyze.
type AnalyzeRequest struct {
	ChromatogramID      string             `json:"chromatogram_id"`
	Simulation          []SimulatedPeakRef `json:"simulation,omitempty"`
	RunID               string             `json:"run_id,omitempty"`
	BlankChromatogramID string             `json:"blank_chromatogram_id,omitempty"`
}

// Finding represents one rule-based diagnosis conclusion.
type Finding struct {
	FaultCode   string         `json:"fault_code"`
	Title       string         `json:"title"`
	Severity    string         `json:"severity"`
	Description string         `json:"description"`
	Confidence  float64        `json:"confidence"`
	Evidence    map[string]any `json:"evidence"`
}

// SkippedRule records why a rule was skipped due to missing reference inputs.
type SkippedRule struct {
	FaultCode string `json:"fault_code"`
	Reason    string `json:"reason"`
}

// DiagnosisOutput is returned by Evaluate and POST /api/v1/diagnosis/analyze.
type DiagnosisOutput struct {
	Findings []Finding     `json:"findings"`
	Skipped  []SkippedRule `json:"skipped"`
}

// DiagnosisInput aggregates all read-only data consumed by the rule engine.
type DiagnosisInput struct {
	Samples          []chromatogram.SamplePoint
	Peaks            []chromatogram.PeakRecord
	NoiseSigma       float64
	FullScale        float64 // optional; computed from Samples if <= 0
	BaselineDriftAbs *float64
	SplitGapS        *float64
	SplitAvgWhS      *float64
	SplitValleyRatio *float64
	ResolutionRs     *float64
	Simulation       []SimulatedPeakRef
	RunMetrics       *instrument.TrackingMetrics
	HasBlank         bool
	BlankPeaks       []chromatogram.PeakRecord
	BlankNoiseSigma  float64
}

// DiagnosisCaseCheck is one actionable check item in the seed case library.
type DiagnosisCaseCheck struct {
	ID        string `json:"id"`
	CaseID    string `json:"case_id"`
	CheckText string `json:"check_text"`
	SortOrder int    `json:"sort_order"`
}

// DiagnosisCase represents one reproducible diagnosis case in the seed library.
type DiagnosisCase struct {
	ID               string               `json:"id"`
	Title            string               `json:"title"`
	FaultCode        string               `json:"fault_code"`
	Description      string               `json:"description"`
	SymptomJSON      string               `json:"symptom_json"`
	ExpectedSeverity string               `json:"expected_severity"`
	CreatedAt        string               `json:"created_at"`
	Checks           []DiagnosisCaseCheck `json:"checks"`
}
