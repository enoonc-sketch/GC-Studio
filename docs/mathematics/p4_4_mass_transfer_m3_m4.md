# P4.4 M3/M4 传质动力学与非理想峰形方法说明

> 适用范围：等温及程序升温衔接下的毛细管柱（WCOT）与填充柱气/液相传质展宽，以及指数修正高斯峰（EMG）拖尾建模。**PLOT 吸附层传质与非线性等温线（Langmuir）导致的超载前伸峰不在本批范围内。** 所有物理量采用 SI 单位。

## 1. M3 传质动力学与塔板高度物理模型

### 1.1 毛细管柱（WCOT，Golay 方程）
开管柱无填充颗粒涡流扩散（$A = 0$，开管阻碍因子 $\gamma_m = 1$）：
$$H(u) = \frac{B}{u} + (C_m + C_s)u$$
- $B = 2 D_m$
- $C_m = \frac{1 + 6k' + 11k'^2}{96(1 + k')^2}\frac{d_c^2}{D_m}$（**注意：内径 $d_c$ 形式分母为 `96`；若用柱半径 $r = d_c/2$ 表示则分母为 `24`，即 $\frac{1}{24}r^2 = \frac{1}{96}d_c^2$**，见 Golay 1958 原始推导及 Jennings *Analytical Gas Chromatography* 第 2 版 §5.7 Eq. 5.22b）
- $C_s = \frac{2k'}{3(1 + k')^2}\frac{d_f^2}{D_s}$

### 1.2 填充柱（Van Deemter 物理展开）
$$H(u) = A + \frac{B}{u} + (C_m + C_s)u$$
- $A = 2\lambda d_p$（$\lambda$ 为填充结构因子，默认 `1.0`，见 Giddings *Dynamics of Chromatography*）
- $B = 2\gamma_m D_m$（$\gamma_m$ 为填充床曲折因子，默认 `0.6`，见 Giddings *Dynamics of Chromatography*）
- $C_m = \frac{0.01\,k'^2}{(1 + k')^2}\frac{d_p^2}{D_m}$（系数 `0.01` 取自 Giddings 耦合理论 transchannel 传质因子 $\omega = 0.01$，见 Jennings *Analytical Gas Chromatography* 表 5.3 / §5.7–5.8 与 Giddings *Dynamics of Chromatography*）
- $C_s = \frac{2k'}{3(1 + k')^2}\frac{d_f^2}{D_s}$（沿用 WCOT 均匀液膜形状因子 $q = 2/3$ 的简化薄膜近似；对于球形多孔载体颗粒，经典理论几何因子为 $q = 1/12$，当前统一采用薄膜近似 $q = 2/3$）

解析最优线速度与最小塔板高度：
$$u_{\text{opt}} = \sqrt{\frac{B}{C_m + C_s}}, \qquad H_{\min} = A + 2\sqrt{B(C_m + C_s)}$$

**未保留组分（$k' = 0$）边界说明**：
- 对于 WCOT 毛细管柱，在 96 式下当 $k' = 0$ 时，$C_s = 0$ 但 $C_m = \frac{d_c^2}{96 D_m} > 0$（Taylor–Aris 开管弥散极限），因此 $u_{\text{opt}}$ 与 $H_{\min}$ 仍严格有定义；
- 对于填充柱，在该简化式下当 $k' = 0$ 时 $C_m = C_s = 0 \implies C = 0$，非零流速下不产生有限 $u_{\text{opt}} = \sqrt{B/C}$，因此填充柱模式下要求 $k' > 0$。

### 1.3 扩散系数 $D_m$ 与 $D_s$（含 Fuller 关联式）
- **气相扩散系数 $D_m$**：优先采用用户输入；未给时由 **Fuller–Schettler–Giddings 关联式**（Fuller, Schettler, Giddings, *Ind. Eng. Chem.* 1966, 58, 18–27）按柱平均绝对压力 $\bar{P} = P_o / j$ 与柱温 $T$ 估算：
  $$D_m = \frac{1.00 \times 10^{-7}\,T^{1.75}\sqrt{\frac{1}{M_A} + \frac{1}{M_B}}}{(\bar{P}/101325)\left(V_A^{1/3} + V_B^{1/3}\right)^2}\quad[\text{m}^2/\text{s}]$$
  其中 $M_A, M_B$ 为分子量（$\text{g/mol}$），$V_A, V_B$ 为 Fuller 原子扩散体积（$\text{cm}^3/\text{mol}$）。随温压缩放关系为 $D_m \propto T^{1.75}/P$。
- **固定相扩散系数 $D_s$**：无通用关联式，**必须由用户输入**；缺失时 $C_s$ 项明确标记为**“缺参数、不可算”**并返回 `400` 校验错误，绝不编造假数。

### 1.4 退化、参考算例与 P4.1 / P4.3 衔接
- **WCOT 参考算例**（$L = 30\text{ m}$，$d_c = 2.5\times 10^{-4}\text{ m}$，$d_f = 2.5\times 10^{-7}\text{ m}$，$D_m = 3.5\times 10^{-5}\text{ m}^2/\text{s}$，$D_s = 1.0\times 10^{-10}\text{ m}^2/\text{s}$，$k' = 2.0$）：
  - $f(k'=2) = \frac{1 + 12 + 44}{96 \times 9} = \frac{57}{864} = 0.06597222222222222$
  - $B = 7.0\times 10^{-5}\text{ m}^2/\text{s}$，$C_m = 1.1780753968253971\times 10^{-4}\text{ s}$，$C_s = 9.259259259259259\times 10^{-5}\text{ s}$，$C = 2.104001322751323\times 10^{-4}\text{ s}$
  - $u_{\text{opt}} = 0.5768010147434185\text{ m/s}$，$H_{\min} = 2.4271801959689158\times 10^{-4}\text{ m}$，$N(u_{\text{opt}}) \approx 123600.2$
  - $H(0.15\text{ m/s}) = 4.982266865079365\times 10^{-4}\text{ m}$，$H(0.30\text{ m/s}) = 2.9645337301587303\times 10^{-4}\text{ m}$，$H(0.50\text{ m/s}) = 2.452000661375661\times 10^{-4}\text{ m}$。
- **退化到 M0**：将 M3 算出的 $(A, B, C_m + C_s)$ 代入 M0 公式，得到完全一致的 $H(u)$。
- **与 P4.1 / P4.3 衔接**：H 按 James-Martin 平均柱压 $\bar{P} = P_o / j$ 与平均线速度 $\bar{u} = u_0 j$ 计算；与 P4.3 程序升温衔接时，$D_m(T)$ 与用户给定活性能的 $D_s(T)$ 在洗脱温度 $T_e = T(t_R)$ 下取值。

## 2. M4 指数修正高斯峰（EMG）与矩分析

EMG 为高斯峰（$A_i, t_R, \sigma$）与指数衰减（时间常数 $\tau \ge 0$，代表慢解吸/柱外体积/进样体积展宽）的卷积：
$$y(t) = \frac{A_i}{2\tau}\exp\!\left(-\frac{(t-t_R)^2}{2\sigma^2}\right)\text{erfcx}\!\left(\frac{\sigma/\tau - (t-t_R)/\sigma}{\sqrt{2}}\right)$$
- **退化到 M1**：当 $\tau \to 0$ 时精确退化为标准高斯峰，波形、峰高与面积在容差内与 M1 一致。
- **矩与峰形因子**（参考算例 $A_i = 100$，$t_R = 100\text{ s}$，$\sigma = 1.0\text{ s}$，$\tau = 1.0\text{ s}$）：
  - 零阶矩（面积守恒）：$m_0 = A_i = 100.0$
  - 一阶矩（平均保留时间）：$m_1 = t_R + \tau = 101.0\text{ s}$
  - 二阶中心矩（方差）：$\mu_2 = \sigma^2 + \tau^2 = 2.0\text{ s}^2$，$\sigma_{\text{eff}} = \sqrt{\sigma^2 + \tau^2} = \sqrt{2}\text{ s}$
  - 偏度：$\gamma_1 = 2(\tau / \sigma_{\text{eff}})^3 = 0.7071067811865475$
  - 10% 峰高处不对称因子：$A_s = b_{10} / a_{10} \approx 1.36218007$；拖尾因子：$T_f = (a_{10} + b_{10}) / (2a_{10}) \approx 1.18109003$。
- **采样规则**：复用 M1 规则，$dt \le \sigma_{\text{eff}} / 5$。
