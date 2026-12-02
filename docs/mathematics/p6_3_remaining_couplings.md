# P6.3 虚拟 GC：恒流模式、检测器热滞后耦合与柱轴向温度梯度说明

> 适用范围：纯 Go 恒流模式闭式反解、检测器一阶热模型与 TCD 热导率温度修正、柱轴向线性温度梯度耦合（后端 + API）。所有物理量采用 SI 单位。

## 1. 恒流模式（`FLOW`）闭式压力模型

在毛细管柱可压缩等温层流下，出口处载气线速度为 $u_0 = \frac{d_c^2(P_i^2 - P_o^2)}{64\,\eta\,L\,P_o}$，出口处体积流量 $Q_0 = u_0 \cdot \frac{\pi d_c^2}{4}$，理想气体密度 $\rho_0 = \frac{P_o M}{R T}$，故质量流量：

$$F = \rho_0 Q_0 = \frac{\pi d_c^4 M}{256\,R\,T\,\eta(T)\,L}\bigl(P_i^2 - P_o^2\bigr)$$

其中 $R = 8.314462618\ \text{J/(mol}\cdot\text{K)}$，$M$ 为载气摩尔质量（$\text{kg/mol}$），$\eta(T) = \eta_{\text{ref}}(T/T_{\text{ref}})^{0.7}$。反解得任意实际炉温 $T_{\text{actual}}(t)$ 下的进口绝对压力：

$$P_i(t) = \sqrt{P_o^2 + \frac{256\,F\,R\,T_{\text{actual}}(t)\,\eta(T_{\text{actual}}(t))\,L}{\pi d_c^4 M}}$$

- `FLOW` 模式下每步按上式代数求取 $P_i(t)$（无一阶压力滞后），就绪检查跳过压力稳定项；压力偏差指标统计实际 $P_i(t)$ 与设定温度下理想 $P_{i,\text{ideal}}(t)$ 之差。

## 2. 检测器一阶热模型与 M2 响应耦合

- **一阶热滞后**（默认 $\tau_{\text{det}} = 10.0\text{ s}$，一阶近似，非厂家标定）：已开启检测器按 $T_{\text{det}}(t+\Delta t) = T_{\text{det}}(t) + (T_{\text{setpoint}} - T_{\text{det}}(t))(1 - e^{-\Delta t/\tau_{\text{det}}})$ 推进；未开启检测器保持原值；冷却段不推进检测器温度。
- **TCD 响应修正**：假设输入的 `CarrierThermalCondWMK` 与 `ComponentThermalCondWMK` 为检测器设定温度 $T_{\text{setpoint}}$ 下的标定值。在组分洗脱时刻 $t_R$ 插值求得 $T_{\text{det}}(t_R)$，按同源 0.7 幂律修正热导率：
  $$\lambda\bigl(T_{\text{det}}(t_R)\bigr) = \lambda_{\text{setpoint}}\left(\frac{T_{\text{det}}(t_R)}{T_{\text{setpoint}}}\right)^{0.7}$$
  随后调用 `ApplyM2TCD`。
- **FID 响应**：正比于碳质量流，基本不随检测器温度变化，不做温度修正。

## 3. 柱轴向线性温度梯度

柱内温度场取一阶线性近似（$g = \text{axial\_gradient\_k\_per\_m}$，$\text{K/m}$）：

$$T(z, t) = T_{\text{oven}}(t) + g \cdot z, \qquad 0 \le z \le L$$

- 迁移方程右端升级为 $\text{rhs}(t, z) = \frac{\bar{u}(T(z,t), P_i(t))}{1 + k'(T(z,t))}$，要求全程 $T(z, t) > 0\text{ K}$。
- 洗脱温度取柱出口端 $T(L, t_R) = T_{\text{oven}}(t_R) + g \cdot L$，峰宽 $B(T)/C(T)$ 与 $\bar{u}$ 取洗脱时出口端温度与压力。
- B2.2 耐温硬约束与 `MaxProgramTempK` 取 $\max(T_{\text{set,max}}, T_{\text{actual,max}}) + \max(0, g \cdot L)$。

## 4. 退化一致性与更新后的诚实分界

- **退化一致性**：当 `mode = PRESSURE`、检测器恒温在设定值（$T_{\text{det}} \equiv T_{\text{setpoint}} \implies$ 修正因子恒为 `1`）且 $g = 0$ 时，耦合结果与 P6.2 `ProgrammedPreviewWithTrajectory` 在 `< 1e-9` 相对容差内一致。
- **已解除的分界**：P6.2 中的恒流控制、检测器热滞后与 TCD 响应耦合、柱轴向线性温度梯度三项已由本批解除。
- **仍未耦合的部分**：
  1. **实时/墙钟同步**：仍为数值快算模式（留待 P6.4）。
  2. **检测器基线漂移与温度无关项**：基线偏置与漂移率不随检测器温度动态变化。
  3. **梯度形状假定**：轴向梯度假定为线性且不随时间变化。
  4. **FLOW 模式压力滞后**：`FLOW` 模式按闭式代数解直接给出 $P_i(t)$，不含压力控制阀一阶滞后。
