# P6.4 虚拟 GC：实时同步与墙钟 Pacing 设计说明

> 适用范围：纯 Go 虚拟 GC 步进器重构、异步墙钟 pacing、实时进度查询、完成态结果持久化与重启恢复（后端 + API）。所有物理公式与 P6.3 一致。

## 1. 步进器重构与等价性

将原有一次跑完整段程序的 `SimulateProgramTrackingWithTrajectory` 重构为有状态纯计算步进器 `ProgramTracker`：
- 每次调用 `Step()` 推进一个离散步长 $\Delta t = \text{oven.dt\_s}$（默认 `1.0 s`），覆盖温度程序段与被动冷却段（$P=0$、钳在待机温度、上限 `3600 s`）。
- 步进器不触碰墙钟、数据库或网络；`SimulateProgramTrackingWithTrajectory` 变为循环调用 `Step()` 的薄包装，输出与 P6.3 逐点相对差 $< 10^{-9}$。

## 2. 墙钟 Pacing 与 `time_scale` 语义

- 后台 goroutine 按固定间隔 $\Delta t_{\text{wall}} = \frac{\Delta t}{\text{time\_scale}}$（下限 `1 ms`）触发 `Step()`。
- `time_scale`（默认 `1.0`，有效范围 $0 < \text{time\_scale} \le 3600$）**仅改变墙钟 pacing 速度，不改变任何物理计算**。例如 `time_scale = 60` 时，660 s 程序约 11 s 墙钟完成，最终色谱图与同步 `StartRun` 相对差 $< 10^{-9}$。
- 启动响应中的 `estimated_duration_s = (injectTimeS + totalDurS + coolingDurationS) / timeScale` 由步进器快算预估冷却时长得出，仅作前端/调用方参考预估，不影响后台 pacing。

## 3. 202 / 进度 / 结果 / 中止 / 重启契约

- **并发互斥**：同一台虚拟 GC 同一时刻仅允许一个 `RUNNING` 运行；忙碌时再发起运行返回 `409 INSTRUMENT_BUSY`。
- **进度阶段（`phase`）**：按当前模拟时间 `simulated_time_s` 划分：`< injectTimeS` 为 `INJECT`，`< injectTimeS + totalDurS` 为 `RUNNING`，其余为 `COOLING`。
- **中止与重启一致性**：运行中 `abort` 立即停止 ticker、关加热、阀回 `LOAD`/`NORMAL`、标记 `ABORTED` 并丢弃部分轨迹（不写 `run_results`）；服务重启时，DB 中残留的 `RUNNING` 行一律标记 `ABORTED` 并记事件“服务重启，未完成运行已中止”。

## 4. 更新后的诚实分界

- **本批已解除的分界**：P6.1–P6.3 的“快算同步返回、无法查进度与中途中止”限制已由本批解除。
- **仍保留的诚实分界**：
  1. **色谱图一次性生成**：耦合色谱图在步进完成后一次性调用 `ProgrammedPreviewWithTrajectory` 算出，不随运行逐步长出（逐步绘制属前端职责，不在本批）。
  2. **运行中进度仅存内存**：实时进度与部分轨迹仅驻留内存，服务重启即丢弃并转为 `ABORTED`。
  3. **预计时长为预估值**：`estimated_duration_s` 基于快算冷却时长预估，不保证精确墙钟耗时。
