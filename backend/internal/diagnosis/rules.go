package diagnosis

import (
	"fmt"
	"math"
	"sort"
)

// Documented rule thresholds (project conventions & chromatography practice, not calibrated to specific hardware).
const (
	ThreshBaselineDriftSigmaWarn  = 5.0    // > 5*sigma triggers info/warning
	ThreshBaselineDriftSigmaFault = 10.0   // > 10*sigma triggers fault
	ThreshNoiseFullScaleWarn      = 0.02   // > 2% of full scale triggers warning
	ThreshNoiseFullScaleFault     = 0.05   // > 5% of full scale triggers fault
	ThreshTailingAsWarn           = 1.5    // As > 1.5 triggers warning
	ThreshTailingAsFault          = 2.0    // As > 2.0 triggers fault
	ThreshFrontingAsWarn          = 0.7    // As < 0.7 triggers warning
	ThreshFrontingAsFault         = 0.5    // As < 0.5 triggers fault
	ThreshSplitGapWhRatio         = 0.5    // gap < 0.5 * avg(wh)
	ThreshSplitValleyRatio        = 0.30   // valley > 30% of smaller peak height
	ThreshRetentionShiftPctWarn   = 2.0    // |dtR%| > 2% triggers warning
	ThreshRetentionShiftPctFault  = 5.0    // |dtR%| > 5% triggers fault
	ThreshResolutionWarn          = 1.0    // Rs < 1.0 triggers warning
	ThreshResolutionFault         = 0.8    // Rs < 0.8 triggers fault
	ThreshGhostPeakSigmaWarn      = 6.0    // blank peak > 6*sigma triggers warning
	ThreshGhostPeakSigmaFault     = 15.0   // blank peak > 15*sigma triggers fault
	ThreshOvenMaxDevWarnK         = 2.0    // > 2 K triggers warning
	ThreshOvenRmseDevWarnK        = 1.0    // > 1 K triggers warning
	ThreshOvenMaxDevFaultK        = 5.0    // > 5 K triggers fault
	ThreshOvenRmseDevFaultK       = 2.5    // > 2.5 K triggers fault
	ThreshPressMaxDevWarnPa       = 2000.0 // > 2000 Pa triggers warning
	ThreshPressRmseDevWarnPa      = 1000.0 // > 1000 Pa triggers warning
	ThreshPressMaxDevFaultPa      = 5000.0 // > 5000 Pa triggers fault
	ThreshPressRmseDevFaultPa     = 2500.0 // > 2500 Pa triggers fault
)

func clampConf(v float64) float64 {
	if v < 0.1 {
		return 0.1
	}
	if v > 1.0 {
		return 1.0
	}
	return math.Round(v*1000) / 1000
}

// Evaluate runs all 10 independent diagnosis rules, sorts findings by severity DESC then confidence DESC,
// and returns an explicit info "未发现异常" finding when no fault is triggered.
func Evaluate(in DiagnosisInput) DiagnosisOutput {
	findings := make([]Finding, 0)
	skipped := make([]SkippedRule, 0)

	if f, ok := evalBaselineDrift(in); ok {
		findings = append(findings, f)
	}
	if f, ok := evalBaselineNoiseHigh(in); ok {
		findings = append(findings, f)
	}
	if f, ok := evalPeakTailing(in); ok {
		findings = append(findings, f)
	}
	if f, ok := evalPeakFronting(in); ok {
		findings = append(findings, f)
	}
	if f, ok := evalPeakSplit(in); ok {
		findings = append(findings, f)
	}
	if f, skip, ok := evalRetentionShift(in); ok {
		findings = append(findings, f)
	} else if skip != nil {
		skipped = append(skipped, *skip)
	}
	if f, ok := evalResolutionLow(in); ok {
		findings = append(findings, f)
	}
	if f, skip, ok := evalGhostPeak(in); ok {
		findings = append(findings, f)
	} else if skip != nil {
		skipped = append(skipped, *skip)
	}
	if f, skip, ok := evalOvenUnstable(in); ok {
		findings = append(findings, f)
	} else if skip != nil {
		skipped = append(skipped, *skip)
	}
	if f, skip, ok := evalPressureUnstable(in); ok {
		findings = append(findings, f)
	} else if skip != nil {
		skipped = append(skipped, *skip)
	}

	sort.Slice(findings, func(i, j int) bool {
		ri := severityRank(findings[i].Severity)
		rj := severityRank(findings[j].Severity)
		if ri != rj {
			return ri > rj
		}
		if findings[i].Confidence != findings[j].Confidence {
			return findings[i].Confidence > findings[j].Confidence
		}
		return findings[i].FaultCode < findings[j].FaultCode
	})

	if len(findings) == 0 {
		findings = append(findings, Finding{
			FaultCode:   FaultNone,
			Title:       "未发现异常",
			Severity:    SeverityInfo,
			Description: "已执行全部可用规则检查未发现异常：当前色谱峰形、基线噪声与运行指标均在设定阈值内；建议结合空白与仿真对照定期复查。",
			Confidence:  1.0,
			Evidence:    map[string]any{"evaluated_peaks": len(in.Peaks)},
		})
	}

	return DiagnosisOutput{
		Findings: findings,
		Skipped:  skipped,
	}
}

// Rule 1: BASELINE_DRIFT
func evalBaselineDrift(in DiagnosisInput) (Finding, bool) {
	if in.NoiseSigma <= 0 {
		return Finding{}, false
	}
	var drift float64
	if in.BaselineDriftAbs != nil {
		drift = math.Abs(*in.BaselineDriftAbs)
	} else if len(in.Samples) >= 4 {
		// Compare median/mean of first 5% vs last 5% of samples as monotonic drift proxy.
		n := len(in.Samples)
		win := n / 20
		if win < 1 {
			win = 1
		}
		var sumStart, sumEnd float64
		for i := 0; i < win; i++ {
			sumStart += in.Samples[i].Response
			sumEnd += in.Samples[n-1-i].Response
		}
		drift = math.Abs((sumEnd / float64(win)) - (sumStart / float64(win)))
	} else {
		return Finding{}, false
	}

	ratio := drift / in.NoiseSigma
	if ratio <= ThreshBaselineDriftSigmaWarn {
		return Finding{}, false
	}
	sev := SeverityInfo
	if ratio > ThreshBaselineDriftSigmaFault {
		sev = SeverityFault
	}
	return Finding{
		FaultCode:   FaultBaselineDrift,
		Title:       "基线漂移",
		Severity:    sev,
		Description: fmt.Sprintf("基线在运行窗口内漂移 %.3f（%.2fσ，超过 5σ 阈值）：检测器温度未稳、载气流量漂移、柱流失或进样口污染会导致基线单调偏离；建议检查检测器温度稳定状态、载气流量稳定性与色谱柱老化情况。", drift, ratio),
		Confidence:  clampConf(0.5 + (ratio-ThreshBaselineDriftSigmaWarn)/10.0),
		Evidence:    map[string]any{"baseline_drift_abs": drift, "noise_sigma": in.NoiseSigma, "drift_sigma_ratio": ratio},
	}, true
}

// Rule 2: BASELINE_NOISE_HIGH
func evalBaselineNoiseHigh(in DiagnosisInput) (Finding, bool) {
	if in.NoiseSigma <= 0 {
		return Finding{}, false
	}
	fs := in.FullScale
	if fs <= 0 && len(in.Samples) > 0 {
		minY, maxY := in.Samples[0].Response, in.Samples[0].Response
		for _, pt := range in.Samples[1:] {
			if pt.Response < minY {
				minY = pt.Response
			}
			if pt.Response > maxY {
				maxY = pt.Response
			}
		}
		fs = maxY - minY
	}
	if fs <= 0 {
		return Finding{}, false
	}
	ratio := in.NoiseSigma / fs
	if ratio <= ThreshNoiseFullScaleWarn {
		return Finding{}, false
	}
	sev := SeverityWarning
	if ratio > ThreshNoiseFullScaleFault {
		sev = SeverityFault
	}
	return Finding{
		FaultCode:   FaultBaselineNoiseHigh,
		Title:       "基线噪声偏高",
		Severity:    sev,
		Description: fmt.Sprintf("基线噪声 σ=%.4g 占满量程 %.2f%%（超过 2%% 阈值）：检测器老化、气路泄漏、电磁干扰或载气不纯会抬高高频噪声；建议检漏气路接头、核查载气纯度及过滤器并排查接地干扰。", in.NoiseSigma, ratio*100.0),
		Confidence:  clampConf(0.55 + (ratio-ThreshNoiseFullScaleWarn)*10.0),
		Evidence:    map[string]any{"noise_sigma": in.NoiseSigma, "full_scale": fs, "noise_full_scale_pct": ratio * 100.0},
	}, true
}

// Rule 3: PEAK_TAILING
func evalPeakTailing(in DiagnosisInput) (Finding, bool) {
	maxAs := 0.0
	peakIdx := 0
	for _, pk := range in.Peaks {
		if pk.AsymmetryFactorAs > maxAs {
			maxAs = pk.AsymmetryFactorAs
			peakIdx = pk.PeakIndex
		}
	}
	if maxAs <= ThreshTailingAsWarn {
		return Finding{}, false
	}
	sev := SeverityWarning
	if maxAs > ThreshTailingAsFault {
		sev = SeverityFault
	}
	return Finding{
		FaultCode:   FaultPeakTailing,
		Title:       "色谱峰拖尾",
		Severity:    sev,
		Description: fmt.Sprintf("峰 #%d 在 10%% 高度处不对称因子 As=%.3f（超过 1.5 阈值）：进样口或柱头活性位点、柱过载、死体积或柱温偏低会引起峰尾拉长；建议检查进样口衬管与柱头状态、核实进样量与柱温设置。", peakIdx, maxAs),
		Confidence:  clampConf(0.6 + (maxAs-ThreshTailingAsWarn)/2.0),
		Evidence:    map[string]any{"peak_index": peakIdx, "asymmetry_factor_as": maxAs},
	}, true
}

// Rule 4: PEAK_FRONTING
func evalPeakFronting(in DiagnosisInput) (Finding, bool) {
	minAs := math.Inf(1)
	peakIdx := 0
	for _, pk := range in.Peaks {
		if pk.AsymmetryFactorAs > 0 && pk.AsymmetryFactorAs < minAs {
			minAs = pk.AsymmetryFactorAs
			peakIdx = pk.PeakIndex
		}
	}
	if math.IsInf(minAs, 1) || minAs >= ThreshFrontingAsWarn {
		return Finding{}, false
	}
	sev := SeverityWarning
	if minAs < ThreshFrontingAsFault {
		sev = SeverityFault
	}
	return Finding{
		FaultCode:   FaultPeakFronting,
		Title:       "色谱峰前伸",
		Severity:    sev,
		Description: fmt.Sprintf("峰 #%d 在 10%% 高度处不对称因子 As=%.3f（低于 0.7 阈值）：柱过载、溶剂效应或进样量过大会导致峰前沿展宽；建议减小进样量或增大分流比并检查初始柱温设置。", peakIdx, minAs),
		Confidence:  clampConf(0.6 + (ThreshFrontingAsWarn-minAs)/0.5),
		Evidence:    map[string]any{"peak_index": peakIdx, "asymmetry_factor_as": minAs},
	}, true
}

// Rule 5: PEAK_SPLIT
func evalPeakSplit(in DiagnosisInput) (Finding, bool) {
	if in.SplitGapS != nil && in.SplitAvgWhS != nil && in.SplitValleyRatio != nil && *in.SplitAvgWhS > 0 {
		gapRatio := *in.SplitGapS / *in.SplitAvgWhS
		if gapRatio < ThreshSplitGapWhRatio && *in.SplitValleyRatio > ThreshSplitValleyRatio {
			return Finding{
				FaultCode:   FaultPeakSplit,
				Title:       "色谱峰分裂",
				Severity:    SeverityFault,
				Description: fmt.Sprintf("相邻峰间距仅为平均半峰宽的 %.2f 倍（< 0.5）且谷高占比 %.1f%%（> 30%%）：进样动作不连贯、柱效下降或柱头损坏会导致峰分裂；建议检查进样技术、柱头切口与安装深度。", gapRatio, *in.SplitValleyRatio*100.0),
				Confidence:  clampConf(0.75 + (ThreshSplitGapWhRatio-gapRatio)*0.5),
				Evidence:    map[string]any{"gap_s": *in.SplitGapS, "avg_wh_s": *in.SplitAvgWhS, "valley_ratio": *in.SplitValleyRatio},
			}, true
		}
		return Finding{}, false
	}
	for i := 0; i+1 < len(in.Peaks); i++ {
		p1, p2 := in.Peaks[i], in.Peaks[i+1]
		avgWh := 0.5 * (p1.PeakWidthHalfS + p2.PeakWidthHalfS)
		if avgWh <= 0 {
			continue
		}
		gap := math.Abs(p2.TRs - p1.TRs)
		if gap/avgWh < ThreshSplitGapWhRatio && (p1.Overlapped || p2.Overlapped) {
			return Finding{
				FaultCode:   FaultPeakSplit,
				Title:       "色谱峰分裂",
				Severity:    SeverityFault,
				Description: fmt.Sprintf("峰 #%d 与 #%d 间距 %.3f s 小于 0.5 倍平均半峰宽（%.3f s）且存在重叠谷点：进样技术异常、柱效下降或柱头损坏会导致单峰分裂；建议检查进样针、柱头污染与安装位置。", p1.PeakIndex, p2.PeakIndex, gap, avgWh),
				Confidence:  0.8,
				Evidence:    map[string]any{"peak_1": p1.PeakIndex, "peak_2": p2.PeakIndex, "gap_s": gap, "avg_wh_s": avgWh},
			}, true
		}
	}
	return Finding{}, false
}

// Rule 6: RETENTION_SHIFT
func evalRetentionShift(in DiagnosisInput) (Finding, *SkippedRule, bool) {
	if len(in.Simulation) == 0 {
		return Finding{}, &SkippedRule{FaultCode: FaultRetentionShift, Reason: "无仿真对照峰，未判定保留时间漂移"}, false
	}
	maxPct := 0.0
	bestComp := ""
	bestMeas := 0.0
	bestSim := 0.0
	for _, sp := range in.Simulation {
		if sp.TrS <= 0 {
			continue
		}
		nearest := math.Inf(1)
		nearestTR := 0.0
		for _, mp := range in.Peaks {
			d := math.Abs(mp.TRs - sp.TrS)
			if d < nearest {
				nearest = d
				nearestTR = mp.TRs
			}
		}
		if math.IsInf(nearest, 1) {
			continue
		}
		pct := (nearest / sp.TrS) * 100.0
		if pct > maxPct {
			maxPct = pct
			bestComp = sp.Component
			bestMeas = nearestTR
			bestSim = sp.TrS
		}
	}
	if maxPct <= ThreshRetentionShiftPctWarn {
		return Finding{}, nil, false
	}
	sev := SeverityWarning
	if maxPct > ThreshRetentionShiftPctFault {
		sev = SeverityFault
	}
	return Finding{
		FaultCode:   FaultRetentionShift,
		Title:       "保留时间漂移",
		Severity:    sev,
		Description: fmt.Sprintf("组分 %s 实测 tR=%.3f s 与仿真对照 %.3f s 偏差 %.2f%%（超过 2%% 阈值）：柱温或载气流速漂移、进口压力变化或柱老化会引起保留时间偏移；建议核查柱温、进口压力与色谱柱状态。", bestComp, bestMeas, bestSim, maxPct),
		Confidence:  clampConf(0.6 + (maxPct-ThreshRetentionShiftPctWarn)/10.0),
		Evidence:    map[string]any{"component": bestComp, "measured_tr_s": bestMeas, "simulated_tr_s": bestSim, "shift_pct": maxPct},
	}, nil, true
}

// Rule 7: RESOLUTION_LOW
func evalResolutionLow(in DiagnosisInput) (Finding, bool) {
	minRs := math.Inf(1)
	if in.ResolutionRs != nil {
		minRs = *in.ResolutionRs
	} else {
		for i := 0; i+1 < len(in.Peaks); i++ {
			p1, p2 := in.Peaks[i], in.Peaks[i+1]
			// Rs = 1.18 * (tR2 - tR1) / (wh1 + wh2)
			denom := p1.PeakWidthHalfS + p2.PeakWidthHalfS
			if denom <= 0 {
				continue
			}
			rs := 1.18 * math.Abs(p2.TRs-p1.TRs) / denom
			if rs < minRs {
				minRs = rs
			}
		}
	}
	if math.IsInf(minRs, 1) || minRs >= ThreshResolutionWarn {
		return Finding{}, false
	}
	sev := SeverityWarning
	if minRs < ThreshResolutionFault {
		sev = SeverityFault
	}
	return Finding{
		FaultCode:   FaultResolutionLow,
		Title:       "关键峰对分离度不足",
		Severity:    sev,
		Description: fmt.Sprintf("相邻关键峰对最小分离度 Rs=%.3f（低于 1.0 阈值）：柱效不足、程序升温过快或柱选择不当会导致峰严重重叠；建议降低升温速率、核查载气线速度并复核色谱柱规格。", minRs),
		Confidence:  clampConf(0.65 + (ThreshResolutionWarn-minRs)*0.5),
		Evidence:    map[string]any{"min_resolution_rs": minRs},
	}, true
}

// Rule 8: GHOST_PEAK
func evalGhostPeak(in DiagnosisInput) (Finding, *SkippedRule, bool) {
	if !in.HasBlank {
		return Finding{}, &SkippedRule{FaultCode: FaultGhostPeak, Reason: "无空白对照色谱图，未判定鬼峰"}, false
	}
	if in.BlankNoiseSigma <= 0 {
		return Finding{}, nil, false
	}
	maxRatio := 0.0
	maxHeight := 0.0
	for _, pk := range in.BlankPeaks {
		r := pk.PeakHeight / in.BlankNoiseSigma
		if r > maxRatio {
			maxRatio = r
			maxHeight = pk.PeakHeight
		}
	}
	if maxRatio <= ThreshGhostPeakSigmaWarn {
		return Finding{}, nil, false
	}
	sev := SeverityWarning
	if maxRatio > ThreshGhostPeakSigmaFault {
		sev = SeverityFault
	}
	return Finding{
		FaultCode:   FaultGhostPeak,
		Title:       "空白对照检出鬼峰",
		Severity:    sev,
		Description: fmt.Sprintf("空白对照检出峰高 %.4g（%.2fσ，超过 6σ 阈值）：进样口残留、载气污染或柱流失会在空白运行中产生鬼峰；建议更换进样口衬管与隔垫、老化色谱柱并检查载气过滤器。", maxHeight, maxRatio),
		Confidence:  clampConf(0.65 + (maxRatio-ThreshGhostPeakSigmaWarn)/20.0),
		Evidence:    map[string]any{"blank_peak_height": maxHeight, "blank_noise_sigma": in.BlankNoiseSigma, "height_sigma_ratio": maxRatio},
	}, nil, true
}

// Rule 9: OVEN_UNSTABLE
func evalOvenUnstable(in DiagnosisInput) (Finding, *SkippedRule, bool) {
	if in.RunMetrics == nil {
		return Finding{}, &SkippedRule{FaultCode: FaultOvenUnstable, Reason: "未提供 P6 仪器运行记录，未判定柱箱温度稳定性"}, false
	}
	m := in.RunMetrics
	if m.MaxTempDeviationK <= ThreshOvenMaxDevWarnK && m.RmseTempDeviationK <= ThreshOvenRmseDevWarnK {
		return Finding{}, nil, false
	}
	sev := SeverityWarning
	if m.MaxTempDeviationK > ThreshOvenMaxDevFaultK || m.RmseTempDeviationK > ThreshOvenRmseDevFaultK {
		sev = SeverityFault
	}
	return Finding{
		FaultCode:   FaultOvenUnstable,
		Title:       "柱箱温度不稳定",
		Severity:    sev,
		Description: fmt.Sprintf("柱箱最大温差 %.2f K（阈值 2 K）、RMS 温差 %.2f K（阈值 1 K）：PID 参数不当、加热器老化或环境温度波动会导致炉温偏离设定；建议复核 PID 参数、检查柱箱密封与环境温度。", m.MaxTempDeviationK, m.RmseTempDeviationK),
		Confidence:  clampConf(0.65 + math.Max(m.MaxTempDeviationK-ThreshOvenMaxDevWarnK, 0)/10.0),
		Evidence:    map[string]any{"max_temp_deviation_k": m.MaxTempDeviationK, "rmse_temp_deviation_k": m.RmseTempDeviationK},
	}, nil, true
}

// Rule 10: PRESSURE_UNSTABLE
func evalPressureUnstable(in DiagnosisInput) (Finding, *SkippedRule, bool) {
	if in.RunMetrics == nil {
		return Finding{}, &SkippedRule{FaultCode: FaultPressureUnstable, Reason: "未提供 P6 仪器运行记录，未判定进口压力稳定性"}, false
	}
	m := in.RunMetrics
	if m.MaxPressureDeviationPa <= ThreshPressMaxDevWarnPa && m.RmsePressureDeviationPa <= ThreshPressRmseDevWarnPa {
		return Finding{}, nil, false
	}
	sev := SeverityWarning
	if m.MaxPressureDeviationPa > ThreshPressMaxDevFaultPa || m.RmsePressureDeviationPa > ThreshPressRmseDevFaultPa {
		sev = SeverityFault
	}
	return Finding{
		FaultCode:   FaultPressureUnstable,
		Title:       "进口压力不稳定",
		Severity:    sev,
		Description: fmt.Sprintf("进口压力最大偏差 %.1f Pa（阈值 2000 Pa）、RMS 偏差 %.1f Pa（阈值 1000 Pa）：气路泄漏、压力控制器异常或上游供气不稳会引起压力波动；建议检漏气路接头、检查减压阀与压力控制参数。", m.MaxPressureDeviationPa, m.RmsePressureDeviationPa),
		Confidence:  clampConf(0.65 + math.Max(m.MaxPressureDeviationPa-ThreshPressMaxDevWarnPa, 0)/10000.0),
		Evidence:    map[string]any{"max_pressure_deviation_pa": m.MaxPressureDeviationPa, "rmse_pressure_deviation_pa": m.RmsePressureDeviationPa},
	}, nil, true
}
