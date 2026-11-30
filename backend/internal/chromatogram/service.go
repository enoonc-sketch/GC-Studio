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

// Service orchestrates CSV import, sample retrieval, peak detection/integration,
// simulated-vs-measured peak comparison, and Markdown report export in pure Go.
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
		ID:         generatePrefixedID("chr"),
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

func (s *Service) ComparePeaks(ctx context.Context, chromatogramID string, req ComparePeaksRequest) (PeakComparisonResult, error) {
	if strings.TrimSpace(chromatogramID) == "" {
		return PeakComparisonResult{}, invalidFmt(
			"数据集编号 id 不能为空",
			"缺少目标色谱图标识无法对比模拟峰与实测峰",
			"非空数据集 ID",
		)
	}
	tolS, err := validateCompareRequest(req)
	if err != nil {
		return PeakComparisonResult{}, err
	}

	meta, err := s.repo.GetMetaByID(ctx, chromatogramID)
	if err != nil {
		return PeakComparisonResult{}, err
	}
	if meta.AnalyzedAt == nil || strings.TrimSpace(*meta.AnalyzedAt) == "" {
		return PeakComparisonResult{}, ErrPeakNotAnalyzed
	}

	measured, err := s.repo.GetPeaksByChromatogramID(ctx, meta.ID)
	if err != nil {
		return PeakComparisonResult{}, err
	}

	compID := generatePrefixedID("cmp")
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res := computeComparison(compID, meta.ID, now, tolS, req.Note, measured, req.SimulatedPeaks)

	if err := s.repo.SaveComparison(ctx, res); err != nil {
		return PeakComparisonResult{}, err
	}
	return res, nil
}

func (s *Service) GetComparison(ctx context.Context, comparisonID string) (PeakComparisonResult, error) {
	if strings.TrimSpace(comparisonID) == "" {
		return PeakComparisonResult{}, invalidFmt(
			"对比编号 id 不能为空",
			"缺少对比记录标识无法查询对比结果",
			"非空对比记录 ID",
		)
	}
	return s.repo.GetComparisonByID(ctx, comparisonID)
}

func (s *Service) ListComparisons(ctx context.Context, chromatogramID string) ([]PeakComparisonResult, error) {
	if strings.TrimSpace(chromatogramID) == "" {
		return nil, invalidFmt(
			"数据集编号 id 不能为空",
			"缺少目标色谱图标识无法列出对比记录",
			"非空数据集 ID",
		)
	}
	if _, err := s.repo.GetMetaByID(ctx, chromatogramID); err != nil {
		return nil, err
	}
	return s.repo.ListComparisonsByChromatogramID(ctx, chromatogramID)
}

func (s *Service) ExportReportMarkdown(ctx context.Context, chromatogramID string) (string, error) {
	if strings.TrimSpace(chromatogramID) == "" {
		return "", invalidFmt(
			"数据集编号 id 不能为空",
			"缺少目标色谱图标识无法导出报告",
			"非空数据集 ID",
		)
	}
	meta, err := s.repo.GetMetaByID(ctx, chromatogramID)
	if err != nil {
		return "", err
	}

	hasAnalyzed := meta.AnalyzedAt != nil && strings.TrimSpace(*meta.AnalyzedAt) != ""
	var peaks []PeakRecord
	if hasAnalyzed {
		peaks, err = s.repo.GetPeaksByChromatogramID(ctx, meta.ID)
		if err != nil {
			return "", err
		}
	}

	comps, err := s.repo.ListComparisonsByChromatogramID(ctx, meta.ID)
	if err != nil {
		return "", err
	}
	var latestComp *PeakComparisonResult
	if len(comps) > 0 {
		c := comps[0]
		latestComp = &c
	}

	return renderMarkdownReport(meta, hasAnalyzed, peaks, latestComp), nil
}

func generatePrefixedID(prefix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UTC().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}
