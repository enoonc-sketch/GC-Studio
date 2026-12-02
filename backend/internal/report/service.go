package report

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/enoonc-sketch/GC-Studio/backend/internal/chromatogram"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/database"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/diagnosis"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/experiment"
	"github.com/enoonc-sketch/GC-Studio/backend/internal/instrument"
)

// ChromatogramReader abstracts read-only access to P5.1/P5.2 chromatogram, peak, and comparison data.
type ChromatogramReader interface {
	GetChromatogram(ctx context.Context, id string) (chromatogram.ChromatogramDetail, error)
	GetPeaks(ctx context.Context, id string) (chromatogram.PeakAnalysisResult, error)
	GetComparison(ctx context.Context, comparisonID string) (chromatogram.PeakComparisonResult, error)
	ListComparisons(ctx context.Context, chromatogramID string) ([]chromatogram.PeakComparisonResult, error)
}

// InstrumentRunReader abstracts read-only access to P6 instrument runs.
type InstrumentRunReader interface {
	GetRun(ctx context.Context, runID string) (instrument.RunRecord, error)
}

// DiagnosisReader abstracts read-only access to P8.1 rule diagnosis and P8.2 local MLP prediction.
type DiagnosisReader interface {
	Analyze(ctx context.Context, req diagnosis.AnalyzeRequest) (diagnosis.DiagnosisOutput, error)
	Predict(ctx context.Context, req diagnosis.AnalyzeRequest) (diagnosis.PredictOutput, error)
}

// ExperimentReader abstracts read-only access to P4 experiments.
type ExperimentReader interface {
	GetByID(ctx context.Context, id string) (experiment.Experiment, error)
}

// SimulationRunReader abstracts read-only access to persisted P4 simulation runs.
type SimulationRunReader interface {
	GetRun(ctx context.Context, id string) (database.SimulationRun, error)
}

// Service assembles, renders, persists, and serves unified GC-Studio reports without mutating source data.
type Service struct {
	repo       Repository
	appVersion string
	chroms     ChromatogramReader
	runs       InstrumentRunReader
	diag       DiagnosisReader
	exps       ExperimentReader
	simRuns    SimulationRunReader
}

func NewService(
	repo Repository,
	appVersion string,
	chroms ChromatogramReader,
	runs InstrumentRunReader,
	diag DiagnosisReader,
	exps ExperimentReader,
	simRuns SimulationRunReader,
) *Service {
	ver := strings.TrimSpace(appVersion)
	if ver == "" {
		ver = "0.1.0"
	}
	return &Service{
		repo:       repo,
		appVersion: ver,
		chroms:     chroms,
		runs:       runs,
		diag:       diag,
		exps:       exps,
		simRuns:    simRuns,
	}
}

// AssembleReport builds the canonical Report from existing read-only data sources without fabricating missing sections.
func (s *Service) AssembleReport(ctx context.Context, req CreateReportRequest) (Report, ReportSources, error) {
	cid := strings.TrimSpace(req.ChromatogramID)
	if cid == "" {
		return Report{}, ReportSources{}, invalidFmt("色谱图编号 chromatogram_id 不能为空", "缺少目标实测色谱图标识无法生成报告", "已分析的色谱图 ID")
	}
	if s.chroms == nil {
		return Report{}, ReportSources{}, errors.New("chromatogram service is not configured")
	}

	detail, err := s.chroms.GetChromatogram(ctx, cid)
	if err != nil {
		if errors.Is(err, chromatogram.ErrNotFound) {
			return Report{}, ReportSources{}, ErrNotFound
		}
		return Report{}, ReportSources{}, err
	}
	peaksRes, err := s.chroms.GetPeaks(ctx, cid)
	if err != nil {
		return Report{}, ReportSources{}, err
	}

	sources := ReportSources{
		ChromatogramID:      cid,
		RunID:               strings.TrimSpace(req.RunID),
		ComparisonID:        strings.TrimSpace(req.ComparisonID),
		BlankChromatogramID: strings.TrimSpace(req.BlankChromatogramID),
		ExperimentID:        strings.TrimSpace(req.ExperimentID),
		SimulationRunID:     strings.TrimSpace(req.SimulationRunID),
	}

	var condSec *ConditionsSection
	var simSec *SimulationSection

	// Optional P4 experiment conditions
	if sources.ExperimentID != "" {
		if s.exps == nil {
			return Report{}, ReportSources{}, ErrNotFound
		}
		exp, err := s.exps.GetByID(ctx, sources.ExperimentID)
		if err != nil {
			return Report{}, ReportSources{}, ErrNotFound
		}
		condSec = extractConditionsFromAny("实验记录 "+exp.ID, exp)
	}

	// Optional P4 simulation run
	if sources.SimulationRunID != "" {
		if s.simRuns == nil {
			return Report{}, ReportSources{}, ErrNotFound
		}
		srun, err := s.simRuns.GetRun(ctx, sources.SimulationRunID)
		if err != nil {
			return Report{}, ReportSources{}, ErrNotFound
		}
		if condSec == nil {
			condSec = extractConditionsFromAny("仿真记录 "+srun.ID, srun)
		}
		simSec = extractSimulationFromAny("仿真记录 "+srun.ID, srun)
	}

	// Optional P5.2 comparison (explicit comparison_id or latest comparison for chromatogram)
	var compSec *ComparisonSection
	if sources.ComparisonID != "" {
		compRes, err := s.chroms.GetComparison(ctx, sources.ComparisonID)
		if err != nil {
			if errors.Is(err, chromatogram.ErrNotFound) {
				return Report{}, ReportSources{}, ErrNotFound
			}
			return Report{}, ReportSources{}, err
		}
		compSec = extractComparisonSection(compRes)
	} else if comps, err := s.chroms.ListComparisons(ctx, cid); err == nil && len(comps) > 0 {
		compSec = extractComparisonSection(comps[0])
		sources.ComparisonID = compSec.ComparisonID
	}

	// Optional P6 instrument run
	var runSec *InstrumentRunSection
	if sources.RunID != "" {
		if s.runs == nil {
			return Report{}, ReportSources{}, ErrNotFound
		}
		runRec, err := s.runs.GetRun(ctx, sources.RunID)
		if err != nil {
			if errors.Is(err, instrument.ErrNotFound) {
				return Report{}, ReportSources{}, ErrNotFound
			}
			return Report{}, ReportSources{}, err
		}
		runSec = &InstrumentRunSection{
			RunID:        runRec.ID,
			InstrumentID: runRec.InstrumentID,
			Status:       runRec.Status,
			Metrics:      runRec.Metrics,
			Events:       runRec.Events,
		}
		if condSec == nil {
			condSec = extractConditionsFromAny("仪器运行 "+runRec.ID+" 温度程序", runRec.TempProgram)
		}
		if simSec == nil && len(runRec.PeaksSummary) > 0 {
			rows := make([]SimPeakRow, len(runRec.PeaksSummary))
			for i, pk := range runRec.PeaksSummary {
				rows[i] = SimPeakRow{
					Name:             pk.Name,
					RetentionTimeS:   pk.RetentionTimeS,
					PeakHeightSignal: pk.PeakHeightSignal,
					IntegratedArea:   pk.IntegratedArea,
					PeakWidthHalfS:   pk.PeakWidthHalfS,
				}
			}
			simSec = &SimulationSection{
				SourceLabel: "仪器耦合运行 " + runRec.ID + " 峰汇总",
				Peaks:       rows,
			}
		}
	}

	// P8.1 rule diagnosis & P8.2 local model prediction (read-only)
	diagReq := diagnosis.AnalyzeRequest{
		ChromatogramID:      cid,
		Simulation:          req.Simulation,
		RunID:               sources.RunID,
		BlankChromatogramID: sources.BlankChromatogramID,
	}
	var diagOut diagnosis.DiagnosisOutput
	var predOut *diagnosis.PredictOutput
	if s.diag != nil {
		out, err := s.diag.Analyze(ctx, diagReq)
		if err != nil {
			if errors.Is(err, diagnosis.ErrNotFound) {
				return Report{}, ReportSources{}, ErrNotFound
			}
			return Report{}, ReportSources{}, err
		}
		diagOut = out

		pOut, err := s.diag.Predict(ctx, diagReq)
		if err == nil {
			predOut = &pOut
		} else if !errors.Is(err, diagnosis.ErrModelUnavailable) && !errors.Is(err, diagnosis.ErrNotFound) {
			return Report{}, ReportSources{}, err
		}
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = fmt.Sprintf("GC-Studio 综合分析报告 - %s", detail.Filename)
	}

	rep := Report{
		Title:           title,
		GeneratedAt:     time.Now().UTC().Format(time.RFC3339Nano),
		SoftwareVersion: s.appVersion,
		Kind:            KindComprehensive,
		Sources:         sources,
		Conditions:      condSec,
		Simulation:      simSec,
		Measured: MeasuredSection{
			ChromatogramID: cid,
			Filename:       detail.Filename,
			SampleCount:    detail.NPoints,
			DurationS:      detail.TimeMaxS - detail.TimeMinS,
			NoiseSigma:     peaksRes.NoiseSigma,
			Peaks:          peaksRes.Peaks,
		},
		Comparison:    compSec,
		InstrumentRun: runSec,
		Diagnosis:     diagOut,
		Prediction:    predOut,
		HonestBoundary: []string{
			"本报告仅为已有计算、实测、运行与诊断结果的汇总排版，不产生新结论，不给出“合格/不合格”裁决或综合评分。",
			"所有数字均原样取自对应计算与分析模块；未关联的章节标明“未提供”，绝不凭空填充估算数字。",
			"本地 AI 模型预测为合成规则数据训练的平滑插值，仅供参照，不一致时以规则引擎结论为准。",
			"HTML 与 Markdown 导出由同一份 Report 数据模型渲染生成，数值完全一致，HTML 可离线独立打开与打印。",
		},
	}
	return rep, sources, nil
}

func (s *Service) CreateReport(ctx context.Context, req CreateReportRequest) (ReportSummary, error) {
	if s.repo == nil {
		return ReportSummary{}, errors.New("report repository is not configured")
	}
	rep, sources, err := s.AssembleReport(ctx, req)
	if err != nil {
		return ReportSummary{}, err
	}
	srcRaw, err := json.Marshal(sources)
	if err != nil {
		return ReportSummary{}, err
	}
	rec := ReportRecord{
		ID:          generateReportID(),
		Title:       rep.Title,
		Kind:        rep.Kind,
		SourceJSON:  string(srcRaw),
		ContentMD:   RenderMarkdown(rep),
		ContentHTML: RenderHTML(rep),
		CreatedAt:   rep.GeneratedAt,
	}
	if err := s.repo.CreateReport(ctx, rec); err != nil {
		return ReportSummary{}, err
	}
	return ReportSummary{
		ID:        rec.ID,
		Title:     rec.Title,
		Kind:      rec.Kind,
		CreatedAt: rec.CreatedAt,
	}, nil
}

func (s *Service) GetReport(ctx context.Context, id string) (ReportDetail, error) {
	if strings.TrimSpace(id) == "" {
		return ReportDetail{}, invalidFmt("报告编号 id 不能为空", "缺少目标报告标识无法查询详情", "非空报告 ID")
	}
	if s.repo == nil {
		return ReportDetail{}, ErrNotFound
	}
	rec, err := s.repo.GetReportByID(ctx, id)
	if err != nil {
		return ReportDetail{}, err
	}
	return ReportDetail{
		ID:         rec.ID,
		Title:      rec.Title,
		Kind:       rec.Kind,
		SourceJSON: rec.SourceJSON,
		ContentMD:  rec.ContentMD,
		CreatedAt:  rec.CreatedAt,
	}, nil
}

func (s *Service) GetReportDownload(ctx context.Context, id, format string) (string, string, []byte, error) {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" {
		f = FormatMarkdown
	}
	if f != FormatMarkdown && f != FormatHTML {
		return "", "", nil, invalidFmt(
			fmt.Sprintf("不支持的下载格式 format=%q", format),
			"报告中心仅支持 Markdown 与离线 HTML 两种导出格式",
			"md 或 html（默认 md）",
		)
	}
	if s.repo == nil {
		return "", "", nil, ErrNotFound
	}
	rec, err := s.repo.GetReportByID(ctx, id)
	if err != nil {
		return "", "", nil, err
	}
	if f == FormatHTML {
		return fmt.Sprintf("report-%s.html", rec.ID), "text/html; charset=utf-8", []byte(rec.ContentHTML), nil
	}
	return fmt.Sprintf("report-%s.md", rec.ID), "text/markdown; charset=utf-8", []byte(rec.ContentMD), nil
}

func (s *Service) ListReports(ctx context.Context, limit, offset int) ([]ReportSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	if s.repo == nil {
		return []ReportSummary{}, nil
	}
	return s.repo.ListReports(ctx, limit, offset)
}

func (s *Service) DeleteReport(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return invalidFmt("报告编号 id 不能为空", "缺少目标报告标识无法执行删除", "非空报告 ID")
	}
	if s.repo == nil {
		return ErrNotFound
	}
	return s.repo.DeleteReport(ctx, id)
}

func derefFloat64(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func extractComparisonSection(comp chromatogram.PeakComparisonResult) *ComparisonSection {
	rows := make([]ComparisonPairRow, len(comp.Matches))
	for i, m := range comp.Matches {
		name := ""
		if m.SimulatedComponent != nil && strings.TrimSpace(*m.SimulatedComponent) != "" {
			name = *m.SimulatedComponent
		} else if m.MeasuredPeakID != nil {
			name = *m.MeasuredPeakID
		}
		rows[i] = ComparisonPairRow{
			ComponentName: name,
			SimulatedTRs:  derefFloat64(m.SimulatedTrS),
			MeasuredTRs:   derefFloat64(m.MeasuredTrS),
			DeltaTRPct:    derefFloat64(m.DtRPct),
			SimulatedArea: derefFloat64(m.SimulatedArea),
			MeasuredArea:  derefFloat64(m.MeasuredArea),
			DeltaAreaPct:  derefFloat64(m.DAreaPct),
			Matched:       m.Status == chromatogram.MatchStatusMatched,
		}
	}
	return &ComparisonSection{
		ComparisonID: comp.ID,
		MatchedCount: comp.NMatched,
		Pairs:        rows,
	}
}

func extractConditionsFromAny(label string, src any) *ConditionsSection {
	raw, err := json.Marshal(src)
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	// Unwrap Experiment.ParamsSnapshot (JSON object or string).
	if ps, ok := m["params_snapshot"]; ok && ps != nil {
		switch v := ps.(type) {
		case map[string]any:
			m = v
		case string:
			if v != "" {
				var nested map[string]any
				if err := json.Unmarshal([]byte(v), &nested); err == nil {
					m = nested
				}
			}
		}
	}
	// Unwrap SimulationRun.InputSnapshot (JSON string or object).
	if is, ok := m["input_snapshot"]; ok && is != nil {
		switch v := is.(type) {
		case map[string]any:
			m = v
		case string:
			if v != "" {
				var nested map[string]any
				if err := json.Unmarshal([]byte(v), &nested); err == nil {
					m = nested
				}
			}
		}
	}
	// Drill down into temperature_program when present.
	if tp, ok := m["temperature_program"].(map[string]any); ok {
		m = tp
	}
	rows := make([][2]string, 0)
	if initT, ok := m["initial_temp_k"].(float64); ok && initT > 0 {
		rows = append(rows, [2]string{"初始柱温", fmtNum(initT) + " K"})
	}
	if initH, ok := m["initial_hold_s"].(float64); ok && initH > 0 {
		rows = append(rows, [2]string{"初始保持时间", fmtNum(initH) + " s"})
	}
	if finH, ok := m["final_hold_s"].(float64); ok && finH > 0 {
		rows = append(rows, [2]string{"末温保持时间", fmtNum(finH) + " s"})
	}
	if len(rows) == 0 {
		return nil
	}
	return &ConditionsSection{SourceLabel: label, SummaryRows: rows}
}

func extractSimulationFromAny(label string, src any) *SimulationSection {
	raw, err := json.Marshal(src)
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	// Unwrap SimulationRun.ResultSummary (JSON string or object).
	if rs, ok := m["result_summary"]; ok && rs != nil {
		switch v := rs.(type) {
		case map[string]any:
			m = v
		case string:
			if v != "" {
				var nested map[string]any
				if err := json.Unmarshal([]byte(v), &nested); err == nil {
					m = nested
				}
			}
		}
	}
	comps, ok := m["components"].([]any)
	if !ok || len(comps) == 0 {
		return nil
	}
	resList, _ := m["resolutions"].([]any)
	rows := make([]SimPeakRow, 0, len(comps))
	for i, item := range comps {
		cm, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name, _ := cm["name"].(string)
		tr, _ := cm["retention_time_s"].(float64)
		h, _ := cm["peak_height_signal"].(float64)
		area, _ := cm["integrated_area"].(float64)
		wh, _ := cm["peak_width_half_s"].(float64)
		var rsVal float64
		if len(resList) == len(comps) {
			switch rv := resList[i].(type) {
			case float64:
				rsVal = rv
			case map[string]any:
				rsVal, _ = rv["resolution"].(float64)
			}
		}
		rows = append(rows, SimPeakRow{
			Name:             name,
			RetentionTimeS:   tr,
			PeakHeightSignal: h,
			IntegratedArea:   area,
			PeakWidthHalfS:   wh,
			Resolution:       rsVal,
		})
	}
	if len(rows) == 0 {
		return nil
	}
	return &SimulationSection{SourceLabel: label, Peaks: rows}
}

func generateReportID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("rep-%d", time.Now().UTC().UnixNano())
	}
	return "rep-" + hex.EncodeToString(b[:])
}
