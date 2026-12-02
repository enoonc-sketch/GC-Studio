# GC Studio 前端视觉规范（浅色专业仪表风）

> 适用范围：`frontend/src/styles/theme.css` 及核心业务组件（`ExperimentEditor.vue`、`ChromatogramChart.vue`、`ColumnSelectorCards.vue`、`ComparisonPanel.vue`、`CompareCharts.vue`）。本规范仅约束视觉呈现与布局，不改动任何路由、API、数据流与计算逻辑；全程离线可用，零外链 CDN 与外部字体图片。

## 1. 设计 Token 表（`frontend/src/styles/theme.css`）

### 1.1 颜色 Token

| Token | 色值 | 用途 |
|---|---|---|
| `--gc-color-primary` | `#1d5fa7` | 全站唯一主色（主要按钮、选中边框、Rs 柱状图合规柱） |
| `--gc-bg-app` | `#f4f6f8` | 页面冷灰底色 |
| `--gc-bg-surface` | `#ffffff` | 卡片、图表、表单容器白底 |
| `--gc-bg-subtle` | `#f8fafc` | 表头、空态与次级面板底色 |
| `--gc-text-primary` | `#111827` | 标题、关键数字与主文案 |
| `--gc-text-secondary` | `#4b5563` | 字段标签、单位与辅助说明 |
| `--gc-text-muted` | `#6b7280` | 次要标注、不合规 Rs 柱状图填充色 |
| `--gc-border-default` | `#d8dee6` | 卡片与表格常规边框 |
| `--gc-chart-grid` | `#e8edf2` | 色谱图淡化网格线 |
| `--gc-chart-axis` | `#94a3b8` | 色谱图坐标轴线 |

### 1.2 两路信号与严重度配色约定（全站一致）

| 类别 | Token | 色值 | 说明 |
|---|---|---|---|
| TCD 信号 | `--gc-signal-tcd` | `#1d5fa7` | `ChromatogramChart.vue` 浓度型检测器曲线固定色 |
| FID 信号 | `--gc-signal-fid` | `#c2410c` | `ChromatogramChart.vue` 质量型检测器曲线固定色 |
| 正常 / 就绪 | `--gc-status-ok` | `#15803d` | 配文字标签（如“在线”“已加载”“合规”“适用”） |
| 诊断 `info` | `--gc-severity-info` | `#0369a1` | 与 P8 规则诊断 `info` 档一致 |
| 诊断 `warning` | `--gc-severity-warning` | `#b45309` | 与 P8 规则诊断 `warning` 档一致 |
| 诊断 `fault` | `--gc-severity-fault` | `#b91c1c` | 与 P8 规则诊断 `fault` 档一致 |

### 1.3 字号、间距与圆角阶梯

- **字号**：小字 `12px`（`--gc-text-xs`）、次级正文 `13px`（`--gc-text-sm`）、正文 `14px`（`--gc-text-base`，用于 `body`）、分区标题 `16px`（`--gc-text-lg`）、页标题 `20px`（`--gc-text-xl`）；数值输入框与对比表格数值列统一使用 `--gc-font-mono` 与 `font-variant-numeric: tabular-nums`。
- **间距**：`4px / 8px / 12px / 16px / 20px / 24px`（`--gc-space-1` 至 `--gc-space-6`）。
- **圆角**：小控件 `4px`、输入框/按钮 `6px`、卡片 `8px`、状态徽章 `999px`。
- **预留说明**：`theme.css` 中同时预留了 `--gc-delta-*`、`--gc-signal-*-area`、`--gc-text-metric*` 及 `.gc-badge` / `.gc-card` 等通用工具类，供后续批次按需接线，当前 5 个组件除 `.gc-error-slot` 外均使用各自 scoped class 搭配 `--gc-*` token。

## 2. 各组件视觉规则

1. **实验编辑器（`ExperimentEditor.vue`）**：
   - 分区标题统一使用 `--gc-text-lg` + 底部 `--gc-border-subtle` 分隔线。
   - 表单行距统一为 `--gc-space-3`，滑杆与数值输入框（`.fine-num`，等宽右对齐）排布一致。
   - 预设场景以等宽卡片网格展示，悬停高亮 `--gc-color-primary`。
   - 错误提示（保留原三段式中文文案）置于固定最小高度占位槽 `.gc-error-slot` 中，避免报错时顶动下方布局。
2. **色谱图（`ChromatogramChart.vue`）**：
   - 通过 `readCssToken` 读取 `--gc-signal-tcd` / `--gc-signal-fid` 固定两路检测器曲线颜色，坐标轴与网格线使用 `--gc-chart-axis` / `--gc-chart-grid`。
   - 图例固定置于顶部右上角（`right: 12`），实时预览徽章 `.live-badge` 置于左上角不与图例重叠。
3. **柱选择卡片（`ColumnSelectorCards.vue`）**：
   - 卡片尺寸与内边距统一；选中态使用 `2px` 主色边框 + `.col-title::before` 勾选符号 `✓ `（双通道，不只靠变色）。
   - 柱长、内径、适用柱温与载气/检测器按两列网格对齐，数值使用 `tabular-nums`。
4. **对比面板与对比图（`ComparisonPanel.vue`、`CompareCharts.vue`）**：
   - `ComparisonPanel.vue` 指标表数值列统一采用 `--gc-font-mono` + `tabular-nums` 右对齐，双次运行校验和一致/差异徽章使用 `--gc-status-ok` 与 `--gc-severity-info`。
   - `CompareCharts.vue` 多候选柱叠加图使用 ECharts 序列自动区分多柱（不合规柱以虚线标识），背景与标题/图例文字读取 `--gc-bg-surface` / `--gc-text-primary`；最小 Rs 柱状图合规柱使用 `--gc-color-primary`，不合规柱使用 `--gc-text-muted`；压降、死时间、最小 Rs 与总分析时间列统一等宽右对齐。

## 3. 空态与加载态清单（与代码实际文案一致）

| 场景 | 实际容器 class | 实际文案 |
|---|---|---|
| 实时预览计算中 | `ChromatogramChart.vue` `.live-badge` | “实时预览计算中...” |
| 色谱图无数据 | `ChromatogramChart.vue` `.chart-empty` | “尚未运行仿真。拖动左侧滑杆或点击“预览计算”即可生成色谱曲线（本地 ECharts 渲染，无外网依赖）。” |
| 无运行结果 | `ComparisonPanel.vue` `.empty-note` | “暂无运行结果。” |
| 无柱库数据 | `ColumnSelectorCards.vue` `.empty-box` | “尚未加载柱库数据（请确认后端已启动并完成数据库迁移）。” |
| 无会话运行历史 | `ExperimentEditor.vue` `.empty-note` | “尚无本次会话运行记录。” |

## 4. 视觉核对清单（本地验收用）

- [ ] `frontend/src/main.ts` 已导入 `./styles/theme.css`，构建产物 CSS 包含 `--gc-*` 定义。
- [ ] 5 个核心组件样式与 ECharts 配置均使用 `--gc-*` token，无散落写死的十六进制颜色值。
- [ ] `ChromatogramChart.vue` 中 TCD 与 FID 曲线颜色固定使用 `--gc-signal-tcd` / `--gc-signal-fid`。
- [ ] `ExperimentEditor.vue` 错误横幅包裹在 `.gc-error-slot` 中，报错出现时不顶动下方布局。
- [ ] 在 `1280px` 与 `1920px` 视口宽度下布局不溢出、不重叠；`npm run build` 零报错。
