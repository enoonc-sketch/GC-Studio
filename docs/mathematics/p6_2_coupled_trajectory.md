# P6.2 虚拟 GC：实际炉温与压力轨迹耦合分离方法说明

> 适用范围：纯 Go 实际 PID 炉温轨迹与一阶滞后进口压力轨迹耦合的色谱分离计算（后端 + API）。所有物理量采用 SI 单位。

## 1. 轨迹线性插值与耦合迁移方程

在 `StartRun` 中，先由 `SimulateProgramTrackingWithTrajectory` 单次离散步进（步长 $\Delta t = \text{oven.dt\_s}$，默认 `1.0 s`）生成覆盖 $[0, t_{\text{total}}]$ 的采样轨迹 $\{(t_k, T_{\text{actual},k}, P_{i,k})\}_{k=0}^{M}$。

1. **分段线性插值**：对任意 RK4 子步时刻 $t$，在相邻采样点 $[t_k, t_{k+1}]$ 间线性插值求得 $T_{\text{actual}}(t)$ 与 $P_i(t)$；超出端点时钳至端点值。
2. **耦合迁移速率**：
   - 容量因子：$k'(T_{\text{actual}}(t)) = k'_{\text{ref}} \exp\!\left(-\frac{\Delta H}{R}\left(\frac{1}{T_{\text{actual}}(t)} - \frac{1}{T_{\text{ref}}}\right)\right)$
   - 载气黏度：$\eta(T_{\text{actual}}(t)) = \eta_{\text{ref}}\left(\frac{T_{\text{actual}}(t)}{T_{\text{ref}}}\right)^{0.7}$
   - 平均线速度：由当前 $P_i(t)$ 与常量出口压 $P_o$ 计算 James-Martin 压缩因子 $j(P_i(t)/P_o)$ 与平均线速度 $\bar{u}\bigl(T_{\text{actual}}(t), P_i(t)\bigr)$
   - 迁移方程：
     $$\frac{dz}{dt} = \frac{\bar{u}\bigl(T_{\text{actual}}(t), P_i(t)\bigr)}{1 + k'\bigl(T_{\text{actual}}(t)\bigr)}, \qquad \int_{0}^{t_R} \frac{dz}{dt}\,dt = L$$
   - 采用 RK4 积分并执行步长减半收敛迭代（相对差 $< 10^{-9}$，最多 8 次）。
3. **洗脱温度与峰宽**：洗脱温度取插值后的实际炉温 $T_e = T_{\text{actual}}(t_R)$，洗脱压力取 $P_{i,e} = P_i(t_R)$，Golay $B(T_e)$、$C(T_e)$ 与 $\bar{u}(T_e, P_{i,e})$ 均按洗脱时的实际值计算。
4. **柱硬约束过冲防护**：B2.2 耐温检查取 $\max(T_{\text{set,max}}, T_{\text{actual,max}})$，防止 PID 过冲超过色谱柱额定耐温；耦合结果的 `MaxProgramTempK` 字段同样取 $\max(\text{设定最高温}, \text{实际最高温})$。
5. **退化一致性**：当 $T_{\text{actual}}(t_k) \equiv T_{\text{setpoint}}(t_k)$ 且 $P_i(t_k) \equiv P_i$（常量）时，当采样点覆盖程序全部拐点时，分段线性插值与设定程序完全重合，从而耦合积分退化为 P4.3 `ProgrammedPreview`，相对误差 $< 10^{-9}$。

## 2. 更新后的诚实分界

- **本批已解除的分界**：P6.1 中“色谱图按设定程序算、不按 PID 实际轨迹算”的限制已由本批解除。
- **仍未耦合的部分**：
  1. **检测器响应**：M2 TCD/FID 参数与炉温无关，不随实际炉温轨迹漂移。
  2. **流量控制器动力学**：仅建一阶进口压力滞后，不含比例阀/质量流量计闭环动力学。
  3. **柱轴向温度梯度**：炉温仍为单点集总温度，不含柱箱内空间温度分布。
  4. **实时/墙钟同步**：运行仍为数值快算模式，不按真实墙钟时长等待。
