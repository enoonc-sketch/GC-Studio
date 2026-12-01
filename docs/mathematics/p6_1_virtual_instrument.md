# P6.1 虚拟 GC：仪器热控、压力滞后与运行周期状态机说明

> 适用范围：纯 Go 虚拟仪器配置、一阶烤箱热模型 + 离散 PID、一阶压力滞后与运行周期状态机（后端 + API）。所有物理量采用 SI 单位。

## 1. 诚实分界与快算时间说明

- **诚实分界**：P6.1 的色谱图与峰汇总由现有 `ProgrammedPreview` 按**设定温度程序**计算；一阶烤箱 PID 与压力滞后实际轨迹仅用于计算偏差指标（最大偏差、均方根偏差、稳定时间）与运行记录。**实际温度/压力轨迹耦合保留时间预测留待 P6.2**，本批不假装已耦合。
- **快算时间说明**：P6.1 运行为数值“快算”——仿真时间（`sim_time_s`）按进样时长、温度程序时长与降温时长推进，墙钟时间（`recorded_at`）仅耗数值计算时间，不按真实秒数等待。

## 2. 一阶烤箱热模型与离散 PID

模型默认参数（`k_heat = 20.0`、`k_loss = 4.0`、`C = 200.0 J/K`、`T_ambient = 298.15 K`、`Kp = 2.0`、`Ki = 0.05`、`Kd = 0.5`、`dt = 1.0 s`）均为**一阶近似模型参数**，不代表任何真实厂家的仪器标定值。

- **一阶热平衡方程**：
  $$\frac{dT}{dt} = \frac{P \cdot k_{\text{heat}} - k_{\text{loss}}(T - T_{\text{ambient}})}{C}, \qquad P \in [0, 100]\,\%$$
- **固定步长离散 PID（带条件积分抗饱和）**：
  $$e_k = T_{\text{set},k} - T_k, \qquad d_k = \begin{cases} 0 & k = 0 \\ \frac{e_k - e_{k-1}}{\Delta t} & k > 0 \end{cases}$$
  $$u_{\text{raw}} = K_p e_k + K_i (I_{k-1} + e_k \Delta t) + K_d d_k, \qquad P_k = \text{clamp}(u_{\text{raw}}, 0, 100)$$
  仅当未饱和或误差方向有助于退出饱和时更新积分项 $I_k = I_{k-1} + e_k \Delta t$；显式欧拉推进 $T_{k+1} = T_k + \Delta t \cdot \frac{dT}{dt}$。

## 3. 进口压力一阶滞后

$$\tau_p \frac{dP}{dt} + P = P_{\text{set}} \implies P_{k+1} = P_k + (P_{\text{set}} - P_k)\bigl(1 - e^{-\Delta t / \tau_p}\bigr)$$

默认 $\tau_p = 2.0\text{ s}$。

## 4. 运行周期状态机（文字图）

    IDLE ──(就绪检查通过)──► READY ──(启动运行)──► INJECT ──(进样保持结束)──► RUNNING ──(程序结束)──► COOLING ──(降至待机温)──► READY
                                                     │                         │                        │
                                                     └──────────────(ABORT)────┴────────(ABORT)─────────┴──► ABORTED (加热关，阀回 LOAD/NORMAL)

## 5. 偏差指标定义

以下偏差指标在运行阶段（`RUNNING`）按离散采样点 $k = 0, 1, \dots, n-1$ 统计，与 `pid.go` 中 `SimulateProgramTracking` 的实现严格一致：

- **最大温度偏差**（`max_temp_deviation_k`，单位 $\text{K}$）：
  $$\Delta T_{\max} = \max_{k} \bigl|T_{\text{actual},k} - T_{\text{setpoint},k}\bigr|$$
- **RMS 温度偏差**（`rmse_temp_deviation_k`，单位 $\text{K}$）：
  $$\Delta T_{\text{RMS}} = \sqrt{\frac{1}{n}\sum_{k=0}^{n-1} \bigl(T_{\text{actual},k} - T_{\text{setpoint},k}\bigr)^2}$$
- **安定时间**（`settling_time_s`，单位 $\text{s}$）：
  记最后一次超出温度容差（$|T_{\text{actual},k} - T_{\text{setpoint},k}| > \text{tol}_T$）的时刻为 $t_{\text{last}}$，则：
  $$t_{\text{settle}} = \begin{cases} 0 & \text{全程在容差内} \\ \min\bigl(t_{\text{last}} + \Delta t,\; t_{\text{total}}\bigr) & \text{存在超容差时刻} \end{cases}$$
  上限为程序总时长 $t_{\text{total}}$（若 $t_{\text{last}} + \Delta t > t_{\text{total}}$ 则取 $t_{\text{total}}$）。
- **压力偏差**（单位 $\text{Pa}$）：同理计算最大压力偏差与 RMS 压力偏差：
  $$\Delta P_{\max} = \max_{k} \bigl|P_{\text{actual},k} - P_{\text{setpoint}}\bigr|, \qquad \Delta P_{\text{RMS}} = \sqrt{\frac{1}{n}\sum_{k=0}^{n-1} \bigl(P_{\text{actual},k} - P_{\text{setpoint}}\bigr)^2}$$
