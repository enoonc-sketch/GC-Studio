package report

import (
	"fmt"
	"html"
	"strconv"
	"strings"
)

// fmtNum formats float64 losslessly so Markdown and HTML contain identical exact numbers.
func fmtNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// RenderMarkdown renders the canonical Report into Markdown without altering any numbers.
func RenderMarkdown(r Report) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# %s\n\n", r.Title)
	fmt.Fprintf(&b, "- **生成时间 (UTC)**：%s\n", r.GeneratedAt)
	fmt.Fprintf(&b, "- **软件版本**：%s\n", r.SoftwareVersion)
	fmt.Fprintf(&b, "- **报告类型**：%s\n", r.Kind)
	fmt.Fprintf(&b, "- **来源色谱图 ID**：`%s`\n\n", r.Sources.ChromatogramID)

	// 1. 实验条件
	b.WriteString("## 1. 实验条件\n\n")
	if r.Conditions == nil || len(r.Conditions.SummaryRows) == 0 {
		b.WriteString("未提供（未提供实验条件输入，本节不补充假设参数）。\n\n")
	} else {
		fmt.Fprintf(&b, "来源：%s。\n\n", r.Conditions.SourceLabel)
		b.WriteString("| 参数项 | 数值与说明 |\n|---|---|\n")
		for _, row := range r.Conditions.SummaryRows {
			fmt.Fprintf(&b, "| %s | %s |\n", row[0], row[1])
		}
		b.WriteString("\n")
	}

	// 2. 仿真结果
	b.WriteString("## 2. 仿真结果\n\n")
	if r.Simulation == nil || len(r.Simulation.Peaks) == 0 {
		b.WriteString("未提供（未提供仿真峰表结果，本节不补充仿真数字）。\n\n")
	} else {
		fmt.Fprintf(&b, "来源：%s（用于与实测保留行为作理论对照）。\n\n", r.Simulation.SourceLabel)
		b.WriteString("| 组分 | 保留时间 tR (s) | 峰高信号 | 积分面积 | 半峰宽 wh (s) | 分离度 Rs |\n|---|---|---|---|---|---|\n")
		for _, p := range r.Simulation.Peaks {
			rsStr := "-"
			if p.Resolution > 0 {
				rsStr = fmtNum(p.Resolution)
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
				p.Name, fmtNum(p.RetentionTimeS), fmtNum(p.PeakHeightSignal), fmtNum(p.IntegratedArea), fmtNum(p.PeakWidthHalfS), rsStr)
		}
		b.WriteString("\n")
	}

	// 3. 实测结果
	b.WriteString("## 3. 实测结果\n\n")
	fmt.Fprintf(&b, "- **文件名称**：%s（采样点数 %d，总时长 %s s，决定时间轴覆盖范围）\n",
		r.Measured.Filename, r.Measured.SampleCount, fmtNum(r.Measured.DurationS))
	fmt.Fprintf(&b, "- **基线噪声 σ**：%s（用于检出限与信噪比评估）\n\n", fmtNum(r.Measured.NoiseSigma))
	if len(r.Measured.Peaks) == 0 {
		b.WriteString("未检出有效色谱峰（峰表为空）。\n\n")
	} else {
		b.WriteString("| 峰序号 | 保留时间 tR (s) | 峰高 | 峰面积 | 半峰宽 wh (s) | 不对称因子 As |\n|---|---|---|---|---|---|\n")
		for _, pk := range r.Measured.Peaks {
			fmt.Fprintf(&b, "| %d | %s | %s | %s | %s | %s |\n",
				pk.PeakIndex, fmtNum(pk.TRs), fmtNum(pk.PeakHeight), fmtNum(pk.PeakArea), fmtNum(pk.PeakWidthHalfS), fmtNum(pk.AsymmetryFactorAs))
		}
		b.WriteString("\n")
	}

	// 4. 实测对比
	b.WriteString("## 4. 实测对比\n\n")
	if r.Comparison == nil {
		b.WriteString("未提供（未做实测对比，无偏差统计数据）。\n\n")
	} else {
		fmt.Fprintf(&b, "- **对比记录 ID**：`%s`，匹配峰数：%d（反映实测与仿真峰位对应程度）\n\n",
			r.Comparison.ComparisonID, r.Comparison.MatchedCount)
		if len(r.Comparison.Pairs) > 0 {
			b.WriteString("| 组分 | 仿真 tR (s) | 实测 tR (s) | ΔtR (%) | 仿真面积 | 实测面积 | Δ面积 (%) | 匹配 |\n|---|---|---|---|---|---|---|---|\n")
			for _, pr := range r.Comparison.Pairs {
				matchedTxt := "否"
				if pr.Matched {
					matchedTxt = "是"
				}
				fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n",
					pr.ComponentName, fmtNum(pr.SimulatedTRs), fmtNum(pr.MeasuredTRs), fmtNum(pr.DeltaTRPct),
					fmtNum(pr.SimulatedArea), fmtNum(pr.MeasuredArea), fmtNum(pr.DeltaAreaPct), matchedTxt)
			}
			b.WriteString("\n")
		}
	}

	// 5. 仪器运行
	b.WriteString("## 5. 仪器运行\n\n")
	if r.InstrumentRun == nil {
		b.WriteString("未提供（未关联仪器运行记录，无温压跟踪偏差统计）。\n\n")
	} else {
		m := r.InstrumentRun.Metrics
		fmt.Fprintf(&b, "- **运行 ID**：`%s`（仪器 `%s`，终态 `%s`）\n", r.InstrumentRun.RunID, r.InstrumentRun.InstrumentID, r.InstrumentRun.Status)
		fmt.Fprintf(&b, "- **炉温最大偏差**：%s K，**炉温 RMS 偏差**：%s K（反映程序升温跟踪精度）\n", fmtNum(m.MaxTempDeviationK), fmtNum(m.RmseTempDeviationK))
		fmt.Fprintf(&b, "- **进口压力最大偏差**：%s Pa，**压力 RMS 偏差**：%s Pa（反映载气稳压/恒流跟踪精度）\n", fmtNum(m.MaxPressureDeviationPa), fmtNum(m.RmsePressureDeviationPa))
		fmt.Fprintf(&b, "- **稳定时间**：%s s，**降温耗时**：%s s\n\n", fmtNum(m.SettlingTimeS), fmtNum(m.CoolingDurationS))
		if len(r.InstrumentRun.Events) > 0 {
			b.WriteString("| 序号 | 模拟时间 (s) | 状态事件 | 说明 |\n|---|---|---|---|\n")
			for _, ev := range r.InstrumentRun.Events {
				fmt.Fprintf(&b, "| %d | %s | %s | %s |\n", ev.Seq, fmtNum(ev.SimTimeS), ev.Event, ev.Detail)
			}
			b.WriteString("\n")
		}
	}

	// 6. 诊断结论
	b.WriteString("## 6. 诊断结论（规则引擎原样输出）\n\n")
	for _, f := range r.Diagnosis.Findings {
		fmt.Fprintf(&b, "- **[%s] %s（`%s`，命中强度 %s）**：%s\n", f.Severity, f.Title, f.FaultCode, fmtNum(f.Confidence), f.Description)
	}
	if len(r.Diagnosis.Skipped) > 0 {
		b.WriteString("\n跳过的规则：\n")
		for _, sk := range r.Diagnosis.Skipped {
			fmt.Fprintf(&b, "- `%s`：%s\n", sk.FaultCode, sk.Reason)
		}
	}
	b.WriteString("\n")

	// 7. 模型预测
	b.WriteString("## 7. 模型预测（本地 MLP 参照输出）\n\n")
	if r.Prediction == nil {
		b.WriteString("未提供（本地 AI 模型未加载或不可用，仅依据规则引擎结果）。\n\n")
	} else {
		fmt.Fprintf(&b, "- **最高概率类别**：`%s`（概率 %s）\n", r.Prediction.TopClass, fmtNum(r.Prediction.TopProbability))
		fmt.Fprintf(&b, "- **与规则结论一致性**：`%s`（规则最高结论 `%s`）— %s\n",
			r.Prediction.Agreement.Status, r.Prediction.Agreement.RuleTopFault, r.Prediction.Agreement.Note)
		if len(r.Prediction.MissingFeatures) > 0 {
			fmt.Fprintf(&b, "- **缺失特征**：%s\n", strings.Join(r.Prediction.MissingFeatures, ", "))
		}
		b.WriteString("\n| 故障代码 | 预测概率 |\n|---|---|\n")
		for _, cp := range r.Prediction.Probabilities {
			fmt.Fprintf(&b, "| %s | %s |\n", cp.FaultCode, fmtNum(cp.Probability))
		}
		b.WriteString("\n")
	}

	// 8. 诚实分界说明
	b.WriteString("## 8. 诚实分界说明\n\n")
	for _, line := range r.HonestBoundary {
		fmt.Fprintf(&b, "- %s\n", line)
	}

	return b.String()
}

// RenderHTML renders the same canonical Report into a self-contained offline HTML document.
func RenderHTML(r Report) string {
	var b strings.Builder
	esc := html.EscapeString

	b.WriteString("<!DOCTYPE html>\n<html lang=\"zh-CN\">\n<head>\n<meta charset=\"utf-8\">\n")
	fmt.Fprintf(&b, "<title>%s</title>\n", esc(r.Title))
	b.WriteString("<style>\n")
	b.WriteString("body{font-family:sans-serif;color:#111;max-width:960px;margin:24px auto;padding:0 16px;line-height:1.5;}\n")
	b.WriteString("h1{font-size:20px;border-bottom:2px solid #222;padding-bottom:8px;}\n")
	b.WriteString("h2{font-size:16px;margin-top:24px;border-bottom:1px solid #ccc;padding-bottom:4px;}\n")
	b.WriteString("table{border-collapse:collapse;width:100%;margin:8px 0 16px;font-size:13px;}\n")
	b.WriteString("th,td{border:1px solid #bbb;padding:6px 8px;text-align:left;}\n")
	b.WriteString("th{background:#f3f4f6;}\n")
	b.WriteString(".missing{color:#555;font-style:italic;}\n")
	b.WriteString("@media print{body{max-width:none;margin:0;padding:0;}}\n")
	b.WriteString("</style>\n</head>\n<body>\n")

	fmt.Fprintf(&b, "<h1>%s</h1>\n<ul>\n", esc(r.Title))
	fmt.Fprintf(&b, "<li><strong>生成时间 (UTC)</strong>：%s</li>\n", esc(r.GeneratedAt))
	fmt.Fprintf(&b, "<li><strong>软件版本</strong>：%s</li>\n", esc(r.SoftwareVersion))
	fmt.Fprintf(&b, "<li><strong>报告类型</strong>：%s</li>\n", esc(r.Kind))
	fmt.Fprintf(&b, "<li><strong>来源色谱图 ID</strong>：<code>%s</code></li>\n</ul>\n", esc(r.Sources.ChromatogramID))

	// 1. 实验条件
	b.WriteString("<h2>1. 实验条件</h2>\n")
	if r.Conditions == nil || len(r.Conditions.SummaryRows) == 0 {
		b.WriteString("<p class=\"missing\">未提供（未提供实验条件输入，本节不补充假设参数）。</p>\n")
	} else {
		fmt.Fprintf(&b, "<p>来源：%s。</p>\n<table><thead><tr><th>参数项</th><th>数值与说明</th></tr></thead><tbody>\n", esc(r.Conditions.SourceLabel))
		for _, row := range r.Conditions.SummaryRows {
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td></tr>\n", esc(row[0]), esc(row[1]))
		}
		b.WriteString("</tbody></table>\n")
	}

	// 2. 仿真结果
	b.WriteString("<h2>2. 仿真结果</h2>\n")
	if r.Simulation == nil || len(r.Simulation.Peaks) == 0 {
		b.WriteString("<p class=\"missing\">未提供（未提供仿真峰表结果，本节不补充仿真数字）。</p>\n")
	} else {
		fmt.Fprintf(&b, "<p>来源：%s（用于与实测保留行为作理论对照）。</p>\n", esc(r.Simulation.SourceLabel))
		b.WriteString("<table><thead><tr><th>组分</th><th>保留时间 tR (s)</th><th>峰高信号</th><th>积分面积</th><th>半峰宽 wh (s)</th><th>分离度 Rs</th></tr></thead><tbody>\n")
		for _, p := range r.Simulation.Peaks {
			rsStr := "-"
			if p.Resolution > 0 {
				rsStr = fmtNum(p.Resolution)
			}
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>\n",
				esc(p.Name), fmtNum(p.RetentionTimeS), fmtNum(p.PeakHeightSignal), fmtNum(p.IntegratedArea), fmtNum(p.PeakWidthHalfS), rsStr)
		}
		b.WriteString("</tbody></table>\n")
	}

	// 3. 实测结果
	b.WriteString("<h2>3. 实测结果</h2>\n<ul>\n")
	fmt.Fprintf(&b, "<li><strong>文件名称</strong>：%s（采样点数 %d，总时长 %s s，决定时间轴覆盖范围）</li>\n",
		esc(r.Measured.Filename), r.Measured.SampleCount, fmtNum(r.Measured.DurationS))
	fmt.Fprintf(&b, "<li><strong>基线噪声 σ</strong>：%s（用于检出限与信噪比评估）</li>\n</ul>\n", fmtNum(r.Measured.NoiseSigma))
	if len(r.Measured.Peaks) == 0 {
		b.WriteString("<p>未检出有效色谱峰（峰表为空）。</p>\n")
	} else {
		b.WriteString("<table><thead><tr><th>峰序号</th><th>保留时间 tR (s)</th><th>峰高</th><th>峰面积</th><th>半峰宽 wh (s)</th><th>不对称因子 As</th></tr></thead><tbody>\n")
		for _, pk := range r.Measured.Peaks {
			fmt.Fprintf(&b, "<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>\n",
				pk.PeakIndex, fmtNum(pk.TRs), fmtNum(pk.PeakHeight), fmtNum(pk.PeakArea), fmtNum(pk.PeakWidthHalfS), fmtNum(pk.AsymmetryFactorAs))
		}
		b.WriteString("</tbody></table>\n")
	}

	// 4. 实测对比
	b.WriteString("<h2>4. 实测对比</h2>\n")
	if r.Comparison == nil {
		b.WriteString("<p class=\"missing\">未提供（未做实测对比，无偏差统计数据）。</p>\n")
	} else {
		fmt.Fprintf(&b, "<p>对比记录 ID：<code>%s</code>，匹配峰数：%d（反映实测与仿真峰位对应程度）。</p>\n",
			esc(r.Comparison.ComparisonID), r.Comparison.MatchedCount)
		if len(r.Comparison.Pairs) > 0 {
			b.WriteString("<table><thead><tr><th>组分</th><th>仿真 tR (s)</th><th>实测 tR (s)</th><th>ΔtR (%)</th><th>仿真面积</th><th>实测面积</th><th>Δ面积 (%)</th><th>匹配</th></tr></thead><tbody>\n")
			for _, pr := range r.Comparison.Pairs {
				matchedTxt := "否"
				if pr.Matched {
					matchedTxt = "是"
				}
				fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>\n",
					esc(pr.ComponentName), fmtNum(pr.SimulatedTRs), fmtNum(pr.MeasuredTRs), fmtNum(pr.DeltaTRPct),
					fmtNum(pr.SimulatedArea), fmtNum(pr.MeasuredArea), fmtNum(pr.DeltaAreaPct), matchedTxt)
			}
			b.WriteString("</tbody></table>\n")
		}
	}

	// 5. 仪器运行
	b.WriteString("<h2>5. 仪器运行</h2>\n")
	if r.InstrumentRun == nil {
		b.WriteString("<p class=\"missing\">未提供（未关联仪器运行记录，无温压跟踪偏差统计）。</p>\n")
	} else {
		m := r.InstrumentRun.Metrics
		b.WriteString("<ul>\n")
		fmt.Fprintf(&b, "<li><strong>运行 ID</strong>：<code>%s</code>（仪器 <code>%s</code>，终态 <code>%s</code>）</li>\n",
			esc(r.InstrumentRun.RunID), esc(r.InstrumentRun.InstrumentID), esc(r.InstrumentRun.Status))
		fmt.Fprintf(&b, "<li><strong>炉温最大偏差</strong>：%s K，<strong>炉温 RMS 偏差</strong>：%s K（反映程序升温跟踪精度）</li>\n",
			fmtNum(m.MaxTempDeviationK), fmtNum(m.RmseTempDeviationK))
		fmt.Fprintf(&b, "<li><strong>进口压力最大偏差</strong>：%s Pa，<strong>压力 RMS 偏差</strong>：%s Pa（反映载气稳压/恒流跟踪精度）</li>\n",
			fmtNum(m.MaxPressureDeviationPa), fmtNum(m.RmsePressureDeviationPa))
		fmt.Fprintf(&b, "<li><strong>稳定时间</strong>：%s s，<strong>降温耗时</strong>：%s s</li>\n</ul>\n",
			fmtNum(m.SettlingTimeS), fmtNum(m.CoolingDurationS))
		if len(r.InstrumentRun.Events) > 0 {
			b.WriteString("<table><thead><tr><th>序号</th><th>模拟时间 (s)</th><th>状态事件</th><th>说明</th></tr></thead><tbody>\n")
			for _, ev := range r.InstrumentRun.Events {
				fmt.Fprintf(&b, "<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td></tr>\n",
					ev.Seq, fmtNum(ev.SimTimeS), esc(ev.Event), esc(ev.Detail))
			}
			b.WriteString("</tbody></table>\n")
		}
	}

	// 6. 诊断结论
	b.WriteString("<h2>6. 诊断结论（规则引擎原样输出）</h2>\n<ul>\n")
	for _, f := range r.Diagnosis.Findings {
		fmt.Fprintf(&b, "<li><strong>[%s] %s（<code>%s</code>，命中强度 %s）</strong>：%s</li>\n",
			esc(f.Severity), esc(f.Title), esc(f.FaultCode), fmtNum(f.Confidence), esc(f.Description))
	}
	b.WriteString("</ul>\n")
	if len(r.Diagnosis.Skipped) > 0 {
		b.WriteString("<p>跳过的规则：</p><ul>\n")
		for _, sk := range r.Diagnosis.Skipped {
			fmt.Fprintf(&b, "<li><code>%s</code>：%s</li>\n", esc(sk.FaultCode), esc(sk.Reason))
		}
		b.WriteString("</ul>\n")
	}

	// 7. 模型预测
	b.WriteString("<h2>7. 模型预测（本地 MLP 参照输出）</h2>\n")
	if r.Prediction == nil {
		b.WriteString("<p class=\"missing\">未提供（本地 AI 模型未加载或不可用，仅依据规则引擎结果）。</p>\n")
	} else {
		b.WriteString("<ul>\n")
		fmt.Fprintf(&b, "<li><strong>最高概率类别</strong>：<code>%s</code>（概率 %s）</li>\n", esc(r.Prediction.TopClass), fmtNum(r.Prediction.TopProbability))
		fmt.Fprintf(&b, "<li><strong>与规则结论一致性</strong>：<code>%s</code>（规则最高结论 <code>%s</code>）— %s</li>\n",
			esc(r.Prediction.Agreement.Status), esc(r.Prediction.Agreement.RuleTopFault), esc(r.Prediction.Agreement.Note))
		if len(r.Prediction.MissingFeatures) > 0 {
			fmt.Fprintf(&b, "<li><strong>缺失特征</strong>：%s</li>\n", esc(strings.Join(r.Prediction.MissingFeatures, ", ")))
		}
		b.WriteString("</ul>\n<table><thead><tr><th>故障代码</th><th>预测概率</th></tr></thead><tbody>\n")
		for _, cp := range r.Prediction.Probabilities {
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td></tr>\n", esc(cp.FaultCode), fmtNum(cp.Probability))
		}
		b.WriteString("</tbody></table>\n")
	}

	// 8. 诚实分界说明
	b.WriteString("<h2>8. 诚实分界说明</h2>\n<ul>\n")
	for _, line := range r.HonestBoundary {
		fmt.Fprintf(&b, "<li>%s</li>\n", esc(line))
	}
	b.WriteString("</ul>\n</body>\n</html>\n")

	return b.String()
}
