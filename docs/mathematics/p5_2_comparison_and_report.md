# P5.2 实测峰与模拟峰对比及 Markdown 报告导出说明

> 适用范围：纯 Go 实测峰与模拟峰偏差对比、持久化与 Markdown 报告生成。本模块不调用仿真引擎（仿真引擎路径在 Linux 上返回 `501 ENGINE_UNSUPPORTED_OS`，须 Windows DLL；模拟峰可由调用方在 Windows 仿真预览/运行后传入，本端点纯算术处理，Linux 与 Windows 行为一致）。

## 1. 匹配规则与 `tolerance_s` 语义

- **前置条件**：目标色谱图须已存在且已完成峰分析；若尚未执行峰分析，返回 `404`（`PEAKS_NOT_ANALYZED`，消息含“尚未执行峰分析”）。
- **候选配对与贪心一对一匹配**：对所有 `(实测峰, 模拟峰)` 组合计算 $|\Delta t_R| = |t_{R,\text{sim}} - t_{R,\text{meas}}|$，按 $|\Delta t_R|$ 升序排序后贪心一对一匹配（每个实测峰与每个模拟峰至多匹配一次），仅保留 $|\Delta t_R| \le \text{tolerance\_s}$ 的配对。
- **`tolerance_s` 约束**：由调用方传入，默认 `1.0` s，须为有限正数（`> 0`），否则返回 `400`。
- **Missing 与 Extra**：未匹配到的实测峰记为 `missing`（模拟侧字段为空）；未匹配到的模拟峰记为 `extra`（实测侧字段为空）。

## 2. 逐峰偏差与汇总指标

逐峰偏差均按 **模拟值 $-$ 实测值** 定义：
- `dtR_s = tR_sim - tR_meas`
- `dtR_pct = (tR_sim - tR_meas) / tR_meas * 100`
- `darea_pct = (area_sim - area_meas) / area_meas * 100`
- `dheight_pct = (height_sim - height_meas) / height_meas * 100`
- `dwh_pct = (wh_sim - wh_meas) / wh_meas * 100`

汇总指标仅输出数字与计数（不做通过/不通过判定、打分或排序）：`n_measured`、`n_simulated`、`n_matched`、`n_missing`、`n_extra`、`mean_abs_dtR_pct`、`max_abs_dtR_pct`、`mean_abs_darea_pct`。

## 3. Markdown 报告数值格式

- 时间量（`tR`、起止时间、半高宽 `wh`）与 `As`、百分比偏差保留 **3 位小数**（`%.3f`）。
- 峰高与峰面积采用 **6 位有效数字**（`%.6g`）。
- 未分析色谱图的报告中，峰表章节输出“尚未执行峰分析”，对比章节输出“未做实测对比”；已分析但无对比的报告中，对比章节输出“未做实测对比”。
