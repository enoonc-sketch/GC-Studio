# API 契约：`POST /api/v1/simulation/mass-transfer-preview`（P4.4）

- **用途**：执行 M3 物理传质塔板高度 + P4.1 压力修正 + M4 EMG 非理想峰形 + M2 检测器的非持久化仿真预览。
- **特性**：纯计算、**不落库**；非法输入或缺少固定相扩散系数 `stationary_diffusivity_m2_s`（标记：`缺参数、不可算`）统一返回 `400` JSON 错误信封。

## 请求体（JSON，SI 单位）

```json
{
  "column": {
    "column_geometry": "capillary",
    "column_length_m": 30.0,
    "inner_diameter_m": 0.00025,
    "film_thickness_m": 0.00000025,
    "linear_velocity_m_s": 0.30,
    "flow_mode": 1
  },
  "carrier": {
    "name": "He",
    "molar_mass_kg_mol": 0.0040026,
    "thermal_cond_w_m_k": 0.15,
    "carrier_mass_flow_kg_s": 1.924e-9,
    "temperature_mode": "isothermal",
    "column_temperature_k": 373.15
  },
  "components": [
    {
      "name": "丙烷 (Propane)",
      "capacity_factor": 2.0,
      "peak_area_mole_fraction_s": 0.02,
      "molar_mass_kg_mol": 0.0441,
      "thermal_cond_w_m_k": 0.018,
      "effective_carbon_number": 3.0,
      "mobile_diffusivity_m2_s": 3.5e-5,
      "stationary_diffusivity_m2_s": 1.0e-10,
      "emg_tau_s": 0.25
    }
  ],
  "sampling": {
    "start_time_s": 0.0,
    "end_time_s": 400.0,
    "sample_interval_s": 0.05,
    "noise_stddev_signal": 0.0,
    "random_seed": 42
  },
  "detector": {
    "type": "TCD",
    "time_constant_tau_s": 0.0,
    "tcd_sensitivity_per_w_m_k": 2.0,
    "saturation_limit_mol_mol": 1.0
  },
  "velocity_grid_m_s": [0.15, 0.30, 0.50]
}
```
