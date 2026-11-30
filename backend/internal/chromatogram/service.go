package chromatogram

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// Service orchestrates CSV import, sample retrieval, and peak detection/integration in pure Go.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) ImportCSV(ctx context.Context, filename string, data []byte) (ChromatogramMeta, error) {
	cleanName := strings.TrimSpace(filepath.Base(filename))
	if cleanName == "" || cleanName == "." {
		cleanName = "imported.csv"
	}

	parsed, err := parseChromatogramCSV(data)
	if err != nil {
		return ChromatogramMeta{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	meta := ChromatogramMeta{
		ID:         generateChromID(),
		Filename:   cleanName,
		ImportedAt: now,
		NPoints:    len(parsed.Points),
		TimeMinS:   parsed.TimeMinS,
		TimeMaxS:   parsed.TimeMaxS,
	}

	if err := s.repo.InsertChromatogramWithSamples(ctx, meta, parsed.Points); err != nil {
		return ChromatogramMeta{}, err
	}
	return meta, nil
}

func (s *Service) GetChromatogram(ctx context.Context, id string) (ChromatogramDetail, error) {
	if strings.TrimSpace(id) == "" {
		return ChromatogramDetail{}, invalidFmt(
			"数据集编号 id 不能为空",
			"缺少目标数据集标识无法检索采样点与元数据",
			"非空数据集 ID",
		)
	}
	return s.repo.GetDetailByID(ctx, id, MaxReturnedSampleRows)
}

func (s *Service) ListChromatograms(ctx context.Context, limit, offset int) ([]ChromatogramMeta, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	return s.repo.ListMetas(ctx, limit, offset)
}

func (s *Service) AnalyzePeaks(ctx context.Context, id string) (PeakAnalysisResult, error) {
	if strings.TrimSpace(id) == "" {
		return PeakAnalysisResult{}, invalidFmt(
			"数据集编号 id 不能为空",
			"缺少目标数据集标识无法执行峰检测与积分",
			"非空数据集 ID",
		)
	}
	meta, err := s.repo.GetMetaByID(ctx, id)
	if err != nil {
		return PeakAnalysisResult{}, err
	}
	samples, err := s.repo.GetAllSamples(ctx, meta.ID)
	if err != nil {
		return PeakAnalysisResult{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	noiseSigma, peaks, err := detectPeaksAndMetrics(meta.ID, now, samples)
	if err != nil {
		return PeakAnalysisResult{}, err
	}

	if err := s.repo.SavePeaks(ctx, meta.ID, now, peaks); err != nil {
		return PeakAnalysisResult{}, err
	}

	return PeakAnalysisResult{
		ChromatogramID: meta.ID,
		NoiseSigma:     noiseSigma,
		PeakCount:      len(peaks),
		Peaks:          peaks,
		AnalyzedAt:     now,
	}, nil
}

func (s *Service) GetPeaks(ctx context.Context, id string) (PeakAnalysisResult, error) {
	if strings.TrimSpace(id) == "" {
		return PeakAnalysisResult{}, invalidFmt(
			"数据集编号 id 不能为空",
			"缺少目标数据集标识无法查询峰分析结果",
			"非空数据集 ID",
		)
	}
	meta, err := s.repo.GetMetaByID(ctx, id)
	if err != nil {
		return PeakAnalysisResult{}, err
	}
	if meta.AnalyzedAt == nil || strings.TrimSpace(*meta.AnalyzedAt) == "" {
		return PeakAnalysisResult{}, ErrPeakNotAnalyzed
	}

	peaks, err := s.repo.GetPeaksByChromatogramID(ctx, meta.ID)
	if err != nil {
		return PeakAnalysisResult{}, err
	}
	if peaks == nil {
		peaks = []PeakRecord{}
	}

	var noiseSigma float64
	if len(peaks) > 0 {
		noiseSigma = peaks[0].NoiseSigma
	}
	return PeakAnalysisResult{
		ChromatogramID: meta.ID,
		NoiseSigma:     noiseSigma,
		PeakCount:      len(peaks),
		Peaks:          peaks,
		AnalyzedAt:     *meta.AnalyzedAt,
	}, nil
}

func generateChromID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("chr-%d", time.Now().UTC().UnixNano())
	}
	return "chr-" + hex.EncodeToString(b[:])
}
