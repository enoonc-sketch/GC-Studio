package diagnosis

import (
	"context"
	"errors"
	"strings"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/chromatogram"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/instrument"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/ml"
)

// ChromatogramReader abstracts read-only access to P5.1 chromatograms and peaks.
type ChromatogramReader interface {
	GetChromatogram(ctx context.Context, id string) (chromatogram.ChromatogramDetail, error)
	GetPeaks(ctx context.Context, id string) (chromatogram.PeakAnalysisResult, error)
}

// RunReader abstracts read-only access to P6 instrument run records.
type RunReader interface {
	GetRun(ctx context.Context, runID string) (instrument.RunRecord, error)
}

// Service coordinates rule-based diagnosis and read-only seed case library access.
type Service struct {
	repo   Repository
	chroms ChromatogramReader
	runs   RunReader
	model  *ml.Model
}

func NewService(repo Repository, chroms ChromatogramReader, runs RunReader) *Service {
	m, _ := loadEmbeddedModel()
	return &Service{
		repo:   repo,
		chroms: chroms,
		runs:   runs,
		model:  m,
	}
}

// NewServiceWithoutModel constructs a Service with no loaded ML model (for 503 tests).
func NewServiceWithoutModel(repo Repository, chroms ChromatogramReader, runs RunReader) *Service {
	return &Service{
		repo:   repo,
		chroms: chroms,
		runs:   runs,
	}
}

func (s *Service) loadAnalyzeInput(ctx context.Context, req AnalyzeRequest) (DiagnosisInput, error) {
	cid := strings.TrimSpace(req.ChromatogramID)
	if cid == "" {
		return DiagnosisInput{}, invalidFmt("色谱图编号 chromatogram_id 不能为空", "缺少目标色谱图标识无法执行规则诊断", "已分析的色谱图 ID")
	}
	if s.chroms == nil {
		return DiagnosisInput{}, errors.New("chromatogram service is not configured")
	}

	detail, err := s.chroms.GetChromatogram(ctx, cid)
	if err != nil {
		if errors.Is(err, chromatogram.ErrNotFound) {
			return DiagnosisInput{}, ErrNotFound
		}
		return DiagnosisInput{}, err
	}
	peaksRes, err := s.chroms.GetPeaks(ctx, cid)
	if err != nil {
		return DiagnosisInput{}, err
	}

	in := DiagnosisInput{
		Samples:    detail.Samples,
		Peaks:      peaksRes.Peaks,
		NoiseSigma: peaksRes.NoiseSigma,
		Simulation: req.Simulation,
	}

	if bid := strings.TrimSpace(req.BlankChromatogramID); bid != "" {
		blankPeaks, err := s.chroms.GetPeaks(ctx, bid)
		if err != nil {
			if errors.Is(err, chromatogram.ErrNotFound) {
				return DiagnosisInput{}, ErrNotFound
			}
			return DiagnosisInput{}, err
		}
		in.HasBlank = true
		in.BlankPeaks = blankPeaks.Peaks
		in.BlankNoiseSigma = blankPeaks.NoiseSigma
	}

	if rid := strings.TrimSpace(req.RunID); rid != "" {
		if s.runs == nil {
			return DiagnosisInput{}, ErrNotFound
		}
		runRec, err := s.runs.GetRun(ctx, rid)
		if err != nil {
			if errors.Is(err, instrument.ErrNotFound) {
				return DiagnosisInput{}, ErrNotFound
			}
			return DiagnosisInput{}, err
		}
		m := runRec.Metrics
		in.RunMetrics = &m
	}

	return in, nil
}

func (s *Service) Analyze(ctx context.Context, req AnalyzeRequest) (DiagnosisOutput, error) {
	in, err := s.loadAnalyzeInput(ctx, req)
	if err != nil {
		return DiagnosisOutput{}, err
	}
	return Evaluate(in), nil
}

func (s *Service) ListCases(ctx context.Context) ([]DiagnosisCase, error) {
	if s.repo == nil {
		return []DiagnosisCase{}, nil
	}
	return s.repo.ListCases(ctx)
}

func (s *Service) GetCaseByID(ctx context.Context, id string) (DiagnosisCase, error) {
	if strings.TrimSpace(id) == "" {
		return DiagnosisCase{}, invalidFmt("案例编号 id 不能为空", "缺少目标案例标识无法查询详情", "非空案例 ID")
	}
	if s.repo == nil {
		return DiagnosisCase{}, ErrNotFound
	}
	return s.repo.GetCaseByID(ctx, id)
}
