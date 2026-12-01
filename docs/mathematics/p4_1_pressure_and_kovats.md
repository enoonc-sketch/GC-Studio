# P4.1 压力修正与等温 Kovats 保留指数数学说明

> 适用范围：等温毛细管柱（不含程序升温与 M3/M4 传质模型）。全部物理量统一采用 SI 单位。

## 1. 公式与假设

1. **James-Martin 压缩性修正**
   - 假设：等温理想气体、一维稳态层流、柱出口为绝对压力 $P_o$、入口为绝对压力 $P_i$（$P_i \ge P_o > 0$）。
   - 压力比：$P = P_i / P_o$
   - 压缩因子：$j = \frac{3(P^2 - 1)}{2(P^3 - 1)}$；当 $P = 1$（$P_i = P_o$）时取解析极限 $j = 1$，此时 $\bar{u} = u_0$、$t_M = L / u_0$。
   - 平均线速度：$\bar{u} = u_0 \cdot j$
   - 修正死时间：$t_M = L / \bar{u}$
2. **毛细管柱压降模型（Hagen-Poiseuille / Golay）**
   - 正向不可压缩近似（`mode = 1`，适用于 $P \approx 1$ 低压降近似）：
     $$\Delta p_{\text{incomp}} = \frac{32 \, \eta \, L \, \bar{u}}{d_c^2}$$
   - 反向可压缩层流（`mode = 2`，等温理想气体严格解，$P_i \ge P_o > 0$）：
     $$u_0 = \frac{d_c^2 (P_i^2 - P_o^2)}{64 \, \eta \, L \, P_o}, \qquad \bar{u} = j \cdot u_0$$
     - **零压差边界语义（$P_i = P_o$，$\Delta p = 0$）**：无驱动压差时流速为零，接口合法返回 `pressure_drop_pa = 0`、`compressibility_j = 1.0`、`outlet_velocity_m_s = 0`、`avg_velocity_m_s = 0`、`incompressible_velocity_m_s = 0`。
3. **等温 Kovats 保留指数**
   - $I = 100 \cdot \left[ n + \frac{\ln t_R'(x) - \ln t_R'(n)}{\ln t_R'(n+1) - \ln t_R'(n)} \right]$
   - 约束：$n \ge 1$，$0 < t_R'(n) \le t_R'(x) \le t_R'(n+1)$。
4. **修正保留时间**
   - $t_R' = t_M \cdot k'$，$t_R = t_M (1 + k')$（与 B1.1 M0 保持一致）。

## 2. 两组可独立手算参考用例

### 用例 1：等温毛细管柱压力修正、反推流速与修正保留时间

- **输入（SI）**：
  - $L = 30.0\text{ m}$，$d_c = 2.5 \times 10^{-4}\text{ m}$，$\eta = 2.30 \times 10^{-5}\text{ Pa}\cdot\text{s}$
  - $P_i = 202650.0\text{ Pa}$，$P_o = 101325.0\text{ Pa}$，$k' = 2.5$
- **公式代入与期望输出**：
  - $P = 202650.0 / 101325.0 = 2.0$
  - $j = \frac{3(2^2 - 1)}{2(2^3 - 1)} = \frac{9}{14} = 0.6428571428571429$
  - $u_0 = \frac{(2.5\times 10^{-4})^2 (202650^2 - 101325^2)}{64 \times 2.30\times 10^{-5} \times 30.0 \times 101325.0} = \frac{0.0189984375}{0.04416} = 0.43021824048913043\text{ m/s}$
  - $\bar{u} = u_0 \cdot j = 0.27656886888586957\text{ m/s}$
  - $t_M = 30.0 / 0.27656886888586957 = 108.4720782959125\text{ s}$
  - $t_R' = 108.4720782959125 \times 2.5 = 271.18019573978125\text{ s}$
  - $t_R = 108.4720782959125 \times 3.5 = 379.6522740356937\text{ s}$
- **正向不可压缩压降附加核对**（$\bar{u} = 0.30\text{ m/s}$）：
  - $\Delta p_{\text{incomp}} = \frac{32 \times 2.30\times 10^{-5} \times 30.0 \times 0.30}{(2.5\times 10^{-4})^2} = 105984.0\text{ Pa}$

### 用例 2：等温 Kovats 保留指数

- **输入（SI）**：
  - $n = 10$（正癸烷），$t_R'(10) = 100.0\text{ s}$，$t_R'(11) = 200.0\text{ s}$，$t_R'(x) = 100\sqrt{2} \approx 141.4213562373095\text{ s}$
- **公式代入与期望输出**：
  - $\frac{\ln(100\sqrt{2}) - \ln(100)}{\ln(200) - \ln(100)} = \frac{0.5 \ln 2}{\ln 2} = 0.5$
  - $I = 100 \times (10 + 0.5) = 1050.0$
