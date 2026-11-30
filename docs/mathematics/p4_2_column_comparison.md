# P4.2 候选柱仿真比较方法说明

> 适用范围：等温毛细管柱多方案定量比较（纯计算依据，不做多目标排序、不打分、不自动推荐）。全部字段统一采用 SI 单位。

## 1. 计算链路与 P4.1 衔接

对输入列表中每一根候选柱（按 `column_ids` 原始顺序）：

1. **柱几何解析**：读取柱库 `gc_column_specs` 中的 `length_m`（$L$）与 `inner_diameter_m`（$d_c$）；若缺失（`NULL`）则回退至请求中的 `column_length_m` / `default_inner_diameter_m`。
2. **正向压降（P4.1 `gc_p4_pressure_drop`, `mode=1`）**：
   $$\Delta p = \frac{32 \, \eta \, L \, \bar{u}_{\text{in}}}{d_c^2}$$
   若请求未显式提供 `inlet_pressure_pa`，则取 $P_i = P_o + \Delta p$；若显式提供（包括 $P_i = P_o$ 即 $P=1$），直接使用请求值。
3. **James-Martin 压力修正（P4.1 `gc_p4_james_martin`）**：
   $$P = \frac{P_i}{P_o}, \qquad j = \frac{3(P^2 - 1)}{2(P^3 - 1)}, \qquad \bar{u} = u_0 \cdot j, \qquad t_M = \frac{L}{\bar{u}}$$
4. **M0 → M1 → M2 完整仿真**：以该柱的 $L$ 与修正后的平均线速度 $\bar{u}$ 驱动 B1.4 的 `Preview` 链路，获得各组分 $\sigma_i$、基线峰宽 $w_{b,i} = 4\sigma_i$、相邻峰分离度 $R_s$、积分峰面积与检测器饱和状态。
5. **修正保留时间（P4.1 `gc_p4_retention_corrected`）与总分析时间**：
   $$t_{R,i} = t_M (1 + k'_i), \qquad t_{\text{total}} = \max_i \left(t_{R,i} + w_{b,i}\right)$$
   其中 $w_{b,i} = 4\sigma_i$ 作为末峰回到基线的峰宽余量。

## 2. 模型适用性判定规则

直接复用 B2.2 硬约束筛选（`columnlib.Service.FilterColumns`）：
- **柱温范围**：校验 `column_temperature_k` 是否在 `[min_temp_k, max_temp_isothermal_k]` 内；规格为 `NULL` 时保守标为 `not_applicable`（`MISSING_TEMP_SPEC`）。
- **载气兼容**：校验载气是否在 `supported_carrier_gases` 列表中。
- **检测器兼容**：校验检测器（`TCD`/`FID`）是否在 `supported_detectors` 列表中。
- 任意一项不满足时，该柱**仍保留在返回列表中**，标注 `applicability = "not_applicable"` 并列出全部 `applicability_reasons`。

## 3. 两组可独立手算参考算例

### 算例 1：不同柱长（30 m vs 60 m，$P_i = P_o = 101325\text{ Pa}$，$P = 1$）
- 输入：$d_c = 2.5\times 10^{-4}\text{ m}$，$\eta = 2.30\times 10^{-5}\text{ Pa}\cdot\text{s}$，$u_0 = 0.30\text{ m/s}$，$A = 10^{-4}\text{ m}$，$B = 4.5\times 10^{-5}\text{ m}^2/\text{s}$，$C = 5\times 10^{-4}\text{ s}$，$k'_1 = 1.0, k'_2 = 2.0$。
- $L = 30\text{ m}$：$\Delta p = 105984.0\text{ Pa}$，$j = 1$，$t_M = 100\text{ s}$，$t_{R,2} = 300\text{ s}$，$R_s = 0.1\sqrt{75000} = 27.386127875258307$。
- $L = 60\text{ m}$：$\Delta p = 211968.0\text{ Pa}$（2 倍），$j = 1$，$t_M = 200\text{ s}$，$t_{R,2} = 600\text{ s}$（2 倍），$R_s = 0.1\sqrt{150000} = 38.72983346207417$（$\sqrt{2}$ 倍）。

### 算例 2：不同内径（0.25 mm vs 0.10 mm，$L = 30\text{ m}$，由正向压降推导 $P_i = P_o + \Delta p$）
- 输入：$L = 30\text{ m}$，$\eta = 2.30\times 10^{-5}\text{ Pa}\cdot\text{s}$，$\bar{u}_{\text{in}} = 0.30\text{ m/s}$，$P_o = 101325.0\text{ Pa}$。
- $d_c = 2.5\times 10^{-4}\text{ m}$：$\Delta p = 105984.0\text{ Pa}$。
- $d_c = 1.0\times 10^{-4}\text{ m}$：$\Delta p = 662400.0\text{ Pa}$（精确 $(0.25/0.10)^2 = 6.25$ 倍），$j$ 减小、$t_M$ 增大。
