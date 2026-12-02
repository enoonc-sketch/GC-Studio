# P4.3 程序升温方法说明

> 适用范围：毛细管柱升温与恒温保留程序仿真（P4.3 后端 + API，不含降温段、M3/M4 传质模型与检测器基线随温度漂移）。所有物理量采用 SI 单位。

## 1. 温度程序模型与上限定义

温度程序由以下部分组成，总时长由各段时长累加自动得出：
- **初始温度** $T_0$（`initial_temp_k`，单位 $\text{K}$，$T_0 > 0$）
- **初始保留** $t_{\text{hold},0}$（`initial_hold_s`，单位 $\text{s}$，$\ge 0$）
- **升温段列表** `ramps`：每段包含升温速率 $r_k$（`ramp_rate_k_per_min`，单位 $\text{K/min}$，$\ge 0$）与目标温度 $T_{\text{target},k}$（`target_temp_k`，单位 $\text{K}$，$T_{\text{target},k} \ge T_{\text{cur}}$）
- **终温保留** $t_{\text{hold,final}}$（`final_hold_s`，单位 $\text{s}$，$\ge 0$）

**约束与上限（本批约定）**：
- 仅支持升温（$r_k \ge 0$）与等温保持，**拒绝负速率**与**目标温度低于当前温度**的降温段。
- **升温段数上限**：`8` 段（`MaxProgramRamps = 8`）。
- **程序总时长上限**：`14400.0` s（即 `4` 小时，`MaxProgramDurationS = 14400.0`）。
- 分段线性温度函数 $T(t)$ 在各时间区间内线性插值，任一时刻 $t$ 均可查询 $T(t)$。若关联了柱 ID，最高温度会复用 B2.2 硬约束检查柱耐温与载气/检测器兼容性。

## 2. van 't Hoff 模型与缺参数处理

每组分采用参考温度形式 van 't Hoff 方程描述容量因子 $k'(T)$ 随温度的变化：

$$\ln k'(T) = \ln k'_{\text{ref}} - \frac{\Delta H}{R}\left(\frac{1}{T} - \frac{1}{T_{\text{ref}}}\right), \qquad R = 8.314462618\ \text{J/(mol}\cdot\text{K)}$$

其中输入为参考温度 $T_{\text{ref}}$（$\text{K}$）、参考保留因子 $k'_{\text{ref}}$ 与摩尔焓变 $\Delta H$（$\text{J/mol}$）。当组分未提供有效 van 't Hoff 参数时，明确标记为**“缺参数、不可算”**并返回 `400` 校验错误，不编造假数。

## 3. 载气黏度、P4.1 压力衔接与迁移方程积分

1. **载气黏度随温度变化**：采用气相温度幂律近似（见 Bird, Stewart, Lightfoot *Transport Phenomena* 气相黏度温度相关性及 GC 毛细管柱理论）：
   $$\eta(T) = \eta_{\text{ref}} \left(\frac{T}{T_{\text{ref}}}\right)^{0.7}$$
2. **与 P4.1 压力修正的衔接（含 $P_i = P_o$ 与 $P_i > P_o$）**：
   - 当 $P_i > P_o > 0$ 时，计算压力比 $P = P_i/P_o$ 与 James-Martin 压缩因子 $j = \frac{3(P^2-1)}{2(P^3-1)}$，出口线速度按毛细管层流关系随 $\eta(T)$ 变化：$u_0(T) = \frac{d_c^2(P_i^2 - P_o^2)}{64\,\eta(T)\,L\,P_o}$，平均线速度为 $\bar{u}(T) = j \cdot u_0(T)$。
   - 当 $P_i = P_o$（$P = 1 \implies j = 1$）且温度随时间变化时，Go 与 C++ 统一按黏度反比缩放线速度：$\bar{u}(T) = \bar{u}_{\text{ref}} \cdot \left(\frac{\eta_{\text{ref}}}{\eta(T)}\right)$。
3. **保留时间数值积分**：求解迁移方程：
   $$\frac{dz}{dt} = \frac{\bar{u}(T(t))}{1 + k'(T(t))}, \qquad \int_0^{t_R} \frac{\bar{u}(T(t))}{1 + k'(T(t))}\,dt = L$$
   采用四阶龙格-库塔（RK4）积分并执行步长减半收敛迭代，直至步长减半相对变化 $< 10^{-9}$。

## 4. 洗脱温度下的峰宽、峰压缩声明与服务/引擎关系

- **峰宽近似与峰压缩未建模声明**：在组分流出时刻 $t_R$ 对应洗脱温度 $T_e = T(t_R)$ 下，毛细管开管柱无涡流扩散（$A = 0$），按 $B(T_e) = B_{\text{ref}} (T_e / T_{\text{ref}})^{1.75}$、$C(T_e) = C_{\text{ref}} (\eta(T_e)/\eta_{\text{ref}})$ 计算 $H(T_e) = B(T_e)/\bar{u}(T_e) + C(T_e)\bar{u}(T_e)$，$N = L/H(T_e)$，$\sigma = t_R/\sqrt{N}$，$w_b = 4\sigma$，$w_h = 2.355\sigma$。**本批未对升温梯度下的热/速度峰压缩效应进行额外建模**，采样间隔校验复用 M1 规则（$dt \le \sigma/5$）。
- **服务层与引擎 C ABI 的关系**：`ProgrammedPreview` 不调用 `gc_tp_simulate_peak`，Go 侧用自写 RK4（`integrateProgrammedRetention`）进行迁移积分与多组分 M1/M2 响应曲线叠加；C++ 引擎 `engine/src/tp.cpp` 导出 `gc_tp_total_duration`、`gc_tp_eval_temperature`、`gc_tp_van_t_hoff` 与 `gc_tp_simulate_peak` 供 C++ 单测与 Go `engineclient` 绑定调用，两份 RK4 实现须保持数值一致（此前三路复核相对差约 `2e-10`）。

## 5. 参考算例与独立数值复核

- **算例 1（零斜率带保留程序退化等温）**：$T_0 = 373.15\text{ K}$、初温保留 $100\text{ s}$、升温段斜率 $0\text{ K/min}$ 至 $373.15\text{ K}$、终温保留 $300\text{ s}$（总时长 $400\text{ s}$）、$k'_{\text{ref}} = 0.5$、$\Delta H = 0$、$P_i = P_o$、$\bar{u} = 0.30\text{ m/s}$、$L = 30\text{ m}$ $\implies t_M = 100\text{ s}$，$t_R = 150.0\text{ s}$，与等温 `preview` 一致。
- **算例 2（$P_i > P_o$ 单线性升温）**：$L = 30\text{ m}$，$d_c = 2.5\times 10^{-4}\text{ m}$，$P_i = 151987.5\text{ Pa}$，$P_o = 101325.0\text{ Pa}$，$\eta_{\text{ref}} = 2.30\times 10^{-5}\text{ Pa}\cdot\text{s}$ @ $373.15\text{ K}$，$T_0 = 353.15\text{ K}$、初温保留 $60\text{ s}$、升温 $10\text{ K/min}$ 至 $413.15\text{ K}$（$360\text{ s}$）、终温保留 $240\text{ s}$（总时长 $660\text{ s}$），组分 $k'_{\text{ref}} = 1.0$ @ $373.15\text{ K}$、$\Delta H = 25000\text{ J/mol}$。独立 Python RK4 参考值：$t_R \approx 462.931253536265\text{ s}$。
- **算例 3（$P_i = P_o$ 变温工况）**：$L = 30\text{ m}$，$d_c = 2.5\times 10^{-4}\text{ m}$，$P_i = P_o = 101325.0\text{ Pa}$（$j = 1$），$\eta_{\text{ref}} = 2.30\times 10^{-5}\text{ Pa}\cdot\text{s}$、$\bar{u}_{\text{ref}} = 0.30\text{ m/s}$ @ $373.15\text{ K}$，$T_0 = 353.15\text{ K}$、初温保留 $30\text{ s}$、升温 $10\text{ K/min}$ 至 $413.15\text{ K}$（$360\text{ s}$）、终温保留 $120\text{ s}$（总时长 $510\text{ s}$），组分 $k'_{\text{ref}} = 1.0$ @ $373.15\text{ K}$、$\Delta H = 25000\text{ J/mol}$。独立 Python RK4 复核（黏度缩放线速度）：$t_R \approx 176.569484694658\text{ s}$。
