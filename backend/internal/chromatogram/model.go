package chromatogram

import (
	"errors"
	"fmt"
)

const (
	MaxCSVFileBytes       int64   = 10 * 1024 * 1024 // 10 MB upload limit
	MaxReturnedSampleRows int     = 50000            // Max rows returned in a single GET detail response
	NoiseMultiplier       float64 = 6.0              // Peak height & prominence threshold = 6 * noise_sigma
)

var (
	ErrInvalidInput    = errors.New("色谱数据输入无效")
	ErrNotFound        = errors.New("色谱数据集不存在")
	ErrPeakNotAnalyzed = errors.New("该色谱数据集尚未执行峰分析，请先调用 POST /api/v1/data/chromatograms/{id}/analyze")
)

// ChromatogramMeta holds metadata for an imported experimental chromatogram.
type ChromatogramMeta struct {
	ID         string  `json:"id"`
	Filename   string  `json:"filename"`
	ImportedAt string  `json:"imported_at"`
	NPoints    int     `json:"n_points"`
	TimeMinS   float64 `json:"time_min_s"`
	TimeMaxS   float64 `json:"time_max_s"`
	AnalyzedAt *string `json:"analyzed_at,omitempty"`
}

// SamplePoint represents one raw sample pair as imported (no unit conversion or resampling).
type SamplePoint struct {
	Seq      int     `json:"seq"`
	TS       float64 `json:"t_s"`
	Response float64 `json:"response"`
}

// ChromatogramDetail combines metadata with raw samples (subject to MaxReturnedSampleRows).
type ChromatogramDetail struct {
	ChromatogramMeta
	SamplesTruncated bool          `json:"samples_truncated"`
	TruncationNotice string        `json:"truncation_notice,omitempty"`
	Samples          []SamplePoint `json:"samples"`
}

// PeakRecord holds detected and integrated peak metrics in SI time units (seconds).
type PeakRecord struct {
	ID                string  `json:"id"`
	ChromatogramID    string  `json:"chromatogram_id"`
	PeakIndex         int     `json:"peak_index"`
	TRs               float64 `json:"t_r_s"`
	StartTimeS        float64 `json:"start_time_s"`
	EndTimeS          float64 `json:"end_time_s"`
	PeakHeight        float64 `json:"peak_height"`
	PeakArea          float64 `json:"peak_area"`
	PeakWidthHalfS    float64 `json:"peak_width_half_s"`
	AsymmetryFactorAs float64 `json:"asymmetry_factor_as"`
	Overlapped        bool    `json:"overlapped"`
	NoiseSigma        float64 `json:"noise_sigma"`
	AnalyzedAt        string  `json:"analyzed_at"`
}

// PeakAnalysisResult wraps peak detection output for a chromatogram.
type PeakAnalysisResult struct {
	ChromatogramID string       `json:"chromatogram_id"`
	NoiseSigma     float64      `json:"noise_sigma"`
	PeakCount      int          `json:"peak_count"`
	Peaks          []PeakRecord `json:"peaks"`
	AnalyzedAt     string       `json:"analyzed_at"`
}

func invalidFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrInvalidInput, detail, why, validRange)
}
