package chromatogram

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	DefaultMatchToleranceS = 1.0
	MaxSimulatedPeaks      = 1000

	MatchStatusMatched = "matched"
	MatchStatusMissing = "missing"
	MatchStatusExtra   = "extra"
)

// SimulatedPeakInput describes a caller-supplied simulated peak (pure data arithmetic;
// simulation engine is not invoked here).
type SimulatedPeakInput struct {
	Component string  `json:"component"`
	TrS       float64 `json:"tr_s"`
	Height    float64 `json:"height"`
	Area      float64 `json:"area"`
	WhS       float64 `json:"wh_s"`
}

// ComparePeaksRequest is the payload for POST /api/v1/data/chromatograms/{id}/compare.
type ComparePeaksRequest struct {
	ToleranceS     *float64             `json:"tolerance_s,omitempty"`
	SimulatedPeaks []SimulatedPeakInput `json:"simulated_peaks"`
	Note           string               `json:"note,omitempty"`
}

// ComparisonMatchRecord holds one matched, missing, or extra peak row.
type ComparisonMatchRecord struct {
	ID                 string   `json:"id"`
	ComparisonID       string   `json:"comparison_id"`
	MatchOrder         int      `json:"match_order"`
	Status             string   `json:"status"`
	MeasuredPeakID     *string  `json:"measured_peak_id,omitempty"`
	SimulatedComponent *string  `json:"simulated_component,omitempty"`
	MeasuredTrS        *float64 `json:"measured_tr_s,omitempty"`
	SimulatedTrS       *float64 `json:"simulated_tr_s,omitempty"`
	MeasuredHeight     *float64 `json:"measured_height,omitempty"`
	SimulatedHeight    *float64 `json:"simulated_height,omitempty"`
	MeasuredArea       *float64 `json:"measured_area,omitempty"`
	SimulatedArea      *float64 `json:"simulated_area,omitempty"`
	MeasuredWhS        *float64 `json:"measured_wh_s,omitempty"`
	SimulatedWhS       *float64 `json:"simulated_wh_s,omitempty"`
	DtRS               *float64 `json:"dtr_s,omitempty"`
	DtRPct             *float64 `json:"dtr_pct,omitempty"`
	DAreaPct           *float64 `json:"darea_pct,omitempty"`
	DHeightPct         *float64 `json:"dheight_pct,omitempty"`
	DWhPct             *float64 `json:"dwh_pct,omitempty"`
}

// PeakComparisonResult holds summary counts/errors and per-peak match records (no pass/fail judgment or ranking).
type PeakComparisonResult struct {
	ID              string                  `json:"id"`
	ChromatogramID  string                  `json:"chromatogram_id"`
	CreatedAt       string                  `json:"created_at"`
	ToleranceS      float64                 `json:"tolerance_s"`
	NMeasured       int                     `json:"n_measured"`
	NSimulated      int                     `json:"n_simulated"`
	NMatched        int                     `json:"n_matched"`
	NMissing        int                     `json:"n_missing"`
	NExtra          int                     `json:"n_extra"`
	MeanAbsDtRPct   float64                 `json:"mean_abs_dtr_pct"`
	MaxAbsDtRPct    float64                 `json:"max_abs_dtr_pct"`
	MeanAbsDAreaPct float64                 `json:"mean_abs_darea_pct"`
	Note            string                  `json:"note"`
	Matches         []ComparisonMatchRecord `json:"matches"`
}

func validateCompareRequest(req ComparePeaksRequest) (float64, error) {
	tol := DefaultMatchToleranceS
	if req.ToleranceS != nil {
		t := *req.ToleranceS
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return 0, invalidFmt(
				"匹配容差 tolerance_s 必须为有限数值",
				"非有限容差无法判定保留时间窗口是否匹配",
				"> 0 s 的有限正数（默认 1.0 s）",
			)
		}
		if t <= 0 {
			return 0, invalidFmt(
				"匹配容差 tolerance_s 必须大于 0",
				"零或负容差窗口无法形成有效保留时间匹配区间",
				"> 0 s 的有限正数（默认 1.0 s）",
			)
		}
		tol = t
	}

	if req.SimulatedPeaks == nil {
		return 0, invalidFmt(
			"simulated_peaks 必须为数组",
			"缺少模拟峰数组无法执行实测与模拟峰对比（无模拟峰时应传空数组 []）",
			"长度 0 到 1000 的模拟峰数组",
		)
	}
	if len(req.SimulatedPeaks) > MaxSimulatedPeaks {
		return 0, invalidFmt(
			"simulated_peaks 数量超出上限（1000）",
			"单次对比过多模拟峰会增加计算与存储开销",
			"0 到 1000 个模拟峰",
		)
	}

	for i, sp := range req.SimulatedPeaks {
		if strings.TrimSpace(sp.Component) == "" {
			return 0, invalidFmt(
				fmt.Sprintf("模拟峰 #%d 的 component 名称不能为空", i+1),
				"组分名称用于标识模拟峰在匹配与报告中的对应关系",
				"非空字符串",
			)
		}
		for _, pair := range []struct {
			name string
			val  float64
		}{
			{"tr_s", sp.TrS},
			{"height", sp.Height},
			{"area", sp.Area},
			{"wh_s", sp.WhS},
		} {
			if math.IsNaN(pair.val) || math.IsInf(pair.val, 0) {
				return 0, invalidFmt(
					fmt.Sprintf("模拟峰 #%d (%s) 的 %s 必须为有限数值", i+1, sp.Component, pair.name),
					"NaN 或 Inf 会导致逐峰偏差与汇总统计失效",
					"有限实数",
				)
			}
		}
	}

	return tol, nil
}

type candidatePair struct {
	mIdx    int
	sIdx    int
	absDtRS float64
}

func computeComparison(
	compID string,
	chromID string,
	createdAt string,
	tolS float64,
	note string,
	measured []PeakRecord,
	simulated []SimulatedPeakInput,
) PeakComparisonResult {
	pairs := make([]candidatePair, 0, len(measured)*len(simulated))
	for mi, m := range measured {
		for si, s := range simulated {
			diff := math.Abs(s.TrS - m.TRs)
			if diff <= tolS {
				pairs = append(pairs, candidatePair{
					mIdx:    mi,
					sIdx:    si,
					absDtRS: diff,
				})
			}
		}
	}

	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].absDtRS != pairs[j].absDtRS {
			return pairs[i].absDtRS < pairs[j].absDtRS
		}
		if pairs[i].mIdx != pairs[j].mIdx {
			return pairs[i].mIdx < pairs[j].mIdx
		}
		return pairs[i].sIdx < pairs[j].sIdx
	})

	usedM := make([]bool, len(measured))
	usedS := make([]bool, len(simulated))
	matchedPairs := make([]candidatePair, 0)

	for _, p := range pairs {
		if !usedM[p.mIdx] && !usedS[p.sIdx] {
			usedM[p.mIdx] = true
			usedS[p.sIdx] = true
			matchedPairs = append(matchedPairs, p)
		}
	}

	matches := make([]ComparisonMatchRecord, 0, len(matchedPairs)+len(measured)+len(simulated))
	order := 1

	var sumAbsDtRPct float64
	var maxAbsDtRPct float64
	var sumAbsDAreaPct float64
	var matchedCount int

	for _, p := range matchedPairs {
		m := measured[p.mIdx]
		s := simulated[p.sIdx]

		mID := m.ID
		sComp := s.Component
		mTr := m.TRs
		sTr := s.TrS
		mH := m.PeakHeight
		sH := s.Height
		mA := m.PeakArea
		sA := s.Area
		mW := m.PeakWidthHalfS
		sW := s.WhS

		dtS := sTr - mTr
		var dtPct *float64
		if mTr != 0 {
			v := (dtS / mTr) * 100.0
			dtPct = &v
			absDt := math.Abs(v)
			sumAbsDtRPct += absDt
			if absDt > maxAbsDtRPct {
				maxAbsDtRPct = absDt
			}
		}

		var dAreaPct *float64
		if mA != 0 {
			v := ((sA - mA) / mA) * 100.0
			dAreaPct = &v
			sumAbsDAreaPct += math.Abs(v)
		}

		var dHPct *float64
		if mH != 0 {
			v := ((sH - mH) / mH) * 100.0
			dHPct = &v
		}

		var dWPct *float64
		if mW != 0 {
			v := ((sW - mW) / mW) * 100.0
			dWPct = &v
		}

		matches = append(matches, ComparisonMatchRecord{
			ID:                 fmt.Sprintf("%s-m-%03d", compID, order),
			ComparisonID:       compID,
			MatchOrder:         order,
			Status:             MatchStatusMatched,
			MeasuredPeakID:     &mID,
			SimulatedComponent: &sComp,
			MeasuredTrS:        &mTr,
			SimulatedTrS:       &sTr,
			MeasuredHeight:     &mH,
			SimulatedHeight:    &sH,
			MeasuredArea:       &mA,
			SimulatedArea:      &sA,
			MeasuredWhS:        &mW,
			SimulatedWhS:       &sW,
			DtRS:               &dtS,
			DtRPct:             dtPct,
			DAreaPct:           dAreaPct,
			DHeightPct:         dHPct,
			DWhPct:             dWPct,
		})
		order++
		matchedCount++
	}

	var missingCount int
	for mi, m := range measured {
		if usedM[mi] {
			continue
		}
		mID := m.ID
		mTr := m.TRs
		mH := m.PeakHeight
		mA := m.PeakArea
		mW := m.PeakWidthHalfS
		matches = append(matches, ComparisonMatchRecord{
			ID:             fmt.Sprintf("%s-m-%03d", compID, order),
			ComparisonID:   compID,
			MatchOrder:     order,
			Status:         MatchStatusMissing,
			MeasuredPeakID: &mID,
			MeasuredTrS:    &mTr,
			MeasuredHeight: &mH,
			MeasuredArea:   &mA,
			MeasuredWhS:    &mW,
		})
		order++
		missingCount++
	}

	var extraCount int
	for si, s := range simulated {
		if usedS[si] {
			continue
		}
		sComp := s.Component
		sTr := s.TrS
		sH := s.Height
		sA := s.Area
		sW := s.WhS
		matches = append(matches, ComparisonMatchRecord{
			ID:                 fmt.Sprintf("%s-m-%03d", compID, order),
			ComparisonID:       compID,
			MatchOrder:         order,
			Status:             MatchStatusExtra,
			SimulatedComponent: &sComp,
			SimulatedTrS:       &sTr,
			SimulatedHeight:    &sH,
			SimulatedArea:      &sA,
			SimulatedWhS:       &sW,
		})
		order++
		extraCount++
	}

	var meanAbsDtR, meanAbsDArea float64
	if matchedCount > 0 {
		meanAbsDtR = sumAbsDtRPct / float64(matchedCount)
		meanAbsDArea = sumAbsDAreaPct / float64(matchedCount)
	}

	return PeakComparisonResult{
		ID:              compID,
		ChromatogramID:  chromID,
		CreatedAt:       createdAt,
		ToleranceS:      tolS,
		NMeasured:       len(measured),
		NSimulated:      len(simulated),
		NMatched:        matchedCount,
		NMissing:        missingCount,
		NExtra:          extraCount,
		MeanAbsDtRPct:   meanAbsDtR,
		MaxAbsDtRPct:    maxAbsDtRPct,
		MeanAbsDAreaPct: meanAbsDArea,
		Note:            strings.TrimSpace(note),
		Matches:         matches,
	}
}

func renderMarkdownReport(
	meta ChromatogramMeta,
	hasAnalyzed bool,
	peaks []PeakRecord,
	latestComp *PeakComparisonResult,
) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# 色谱分析报告：%s (%s)\n\n", meta.Filename, meta.ID))

	sb.WriteString("## 1. 色谱图元数据\n\n")
	sb.WriteString(fmt.Sprintf("- 数据集 ID：`%s`\n", meta.ID))
	sb.WriteString(fmt.Sprintf("- 文件名：`%s`\n", meta.Filename))
	sb.WriteString(fmt.Sprintf("- 导入时间：`%s`\n", meta.ImportedAt))
	sb.WriteString(fmt.Sprintf("- 采样点数：`%d`\n", meta.NPoints))
	sb.WriteString(fmt.Sprintf("- 时间范围：`%.3f` ～ `%.3f` s\n\n", meta.TimeMinS, meta.TimeMaxS))

	sb.WriteString("## 2. 分析方法说明\n\n")
	sb.WriteString("采用一阶差分 MAD 估计噪声（检出高度与突出度阈值均为 6σ），相邻谷点间线性基线扣除后梯形积分，半高宽按半高线性插值计算，10% 高度处不对称因子 As = b10/a10。\n\n")

	sb.WriteString("## 3. 峰检测与积分结果\n\n")
	if !hasAnalyzed {
		sb.WriteString("尚未执行峰分析\n\n")
	} else if len(peaks) == 0 {
		sb.WriteString("已执行峰分析，未检出显著峰（0 个峰）。\n\n")
	} else {
		sb.WriteString("| 峰序号 | 保留时间 tR (s) | 峰高 | 峰面积 | 半高宽 wh (s) | As (10%) | 是否重叠 |\n")
		sb.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
		for _, pk := range peaks {
			ov := "否"
			if pk.Overlapped {
				ov = "是"
			}
			sb.WriteString(fmt.Sprintf(
				"| %d | %.3f | %.6g | %.6g | %.3f | %.3f | %s |\n",
				pk.PeakIndex,
				pk.TRs,
				pk.PeakHeight,
				pk.PeakArea,
				pk.PeakWidthHalfS,
				pk.AsymmetryFactorAs,
				ov,
			))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## 4. 实测对比结果\n\n")
	if latestComp == nil {
		sb.WriteString("未做实测对比\n")
	} else {
		sb.WriteString(fmt.Sprintf("- 对比 ID：`%s`（容差 `%.3f` s，创建时间 `%s`）\n", latestComp.ID, latestComp.ToleranceS, latestComp.CreatedAt))
		sb.WriteString(fmt.Sprintf(
			"- 汇总：实测 `%d`、模拟 `%d`、匹配 `%d`、缺失 `missing` `%d`、多出 `extra` `%d`、平均 |ΔtR%%| `%.3f%%`、最大 |ΔtR%%| `%.3f%%`、平均 |Δ面积%%| `%.3f%%`\n\n",
			latestComp.NMeasured,
			latestComp.NSimulated,
			latestComp.NMatched,
			latestComp.NMissing,
			latestComp.NExtra,
			latestComp.MeanAbsDtRPct,
			latestComp.MaxAbsDtRPct,
			latestComp.MeanAbsDAreaPct,
		))

		var matchedRows, missingRows, extraRows []ComparisonMatchRecord
		for _, m := range latestComp.Matches {
			switch m.Status {
			case MatchStatusMatched:
				matchedRows = append(matchedRows, m)
			case MatchStatusMissing:
				missingRows = append(missingRows, m)
			case MatchStatusExtra:
				extraRows = append(extraRows, m)
			}
		}

		if len(matchedRows) > 0 {
			sb.WriteString("| 状态 | 实测峰 ID | 模拟组分 | 实测 tR (s) | 模拟 tR (s) | ΔtR (s) | ΔtR (%) | Δ面积 (%) | Δ峰高 (%) | Δwh (%) |\n")
			sb.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
			for _, m := range matchedRows {
				sb.WriteString(fmt.Sprintf(
					"| %s | %s | %s | %.3f | %.3f | %.3f | %s | %s | %s | %s |\n",
					m.Status,
					derefStr(m.MeasuredPeakID),
					derefStr(m.SimulatedComponent),
					derefFloat(m.MeasuredTrS),
					derefFloat(m.SimulatedTrS),
					derefFloat(m.DtRS),
					fmtOptPct(m.DtRPct),
					fmtOptPct(m.DAreaPct),
					fmtOptPct(m.DHeightPct),
					fmtOptPct(m.DWhPct),
				))
			}
			sb.WriteString("\n")
		}

		sb.WriteString("### Missing 列表（实测存在、模拟未匹配）\n\n")
		if len(missingRows) == 0 {
			sb.WriteString("- 无\n\n")
		} else {
			for _, m := range missingRows {
				sb.WriteString(fmt.Sprintf("- `%s`：实测 tR = `%.3f` s，峰高 = `%.6g`，面积 = `%.6g`\n", derefStr(m.MeasuredPeakID), derefFloat(m.MeasuredTrS), derefFloat(m.MeasuredHeight), derefFloat(m.MeasuredArea)))
			}
			sb.WriteString("\n")
		}

		sb.WriteString("### Extra 列表（模拟存在、实测未匹配）\n\n")
		if len(extraRows) == 0 {
			sb.WriteString("- 无\n")
		} else {
			for _, m := range extraRows {
				sb.WriteString(fmt.Sprintf("- `%s`：模拟 tR = `%.3f` s，峰高 = `%.6g`，面积 = `%.6g`\n", derefStr(m.SimulatedComponent), derefFloat(m.SimulatedTrS), derefFloat(m.SimulatedHeight), derefFloat(m.SimulatedArea)))
			}
		}
	}

	return sb.String()
}

func derefStr(p *string) string {
	if p == nil {
		return "-"
	}
	return *p
}

func derefFloat(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func fmtOptPct(p *float64) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprintf("%.3f", *p)
}
