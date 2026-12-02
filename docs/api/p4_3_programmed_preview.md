# API 契约：`POST /api/v1/simulation/programmed-preview`（P4.3）

- **用途**：执行程序升温（含升温段与恒温保留，无降温段）的色谱仿真预览。
- **特性**：纯计算、**不落库**；全零斜率退化为等温仿真并与 `/api/v1/simulation/preview` 一致；非法输入统一返回 `400` JSON 错误信封。

## 请求体（JSON，SI 单位）

```json
{
  "column": {
    "column_length_m": 30.0,
    "inner_diameter_m": 0.00025,
    "linear_velocity_m_s": 0.30,
    "van_deemter_a_m": 0.0,
    "van_deemter_b_m2_s": 4.5e-5,
    "van_deemter_c_s": 5.0e-4,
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
      "capacity_factor": 1.0,
      "peak_area_mole_fraction_s": 0.02,
      "molar_mass_kg_mol": 0.0441,
      "thermal_cond_w_m_k": 0.018,
      "effective_carbon_number": 3.0,
      "van_t_hoff": {
        "has_params": true,
        "ref_temp_k": 373.15,
        "ref_k_prime": 1.0,
        "delta_h_j_per_mol": 25000.0
      }
    }
  ],
  "sampling": {
    "start_time_s": 0.0,
    "end_time_s": 660.0,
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
  "inlet_pressure_pa": 151987.5,
  "outlet_pressure_pa": 101325.0,
  "ref_viscosity_pa_s": 2.3e-5,
  "temperature_program": {
    "initial_temp_k": 353.15,
    "initial_hold_s": 60.0,
    "ramps": [
      {
        "ramp_rate_k_per_min": 10.0,
        "target_temp_k": 413.15
      }
    ],
    "final_hold_s": 240.0
  }
}
```

## 错误响应（统一 JSON 信封）

- `400 Bad Request`（`INVALID_JSON` / `INVALID_INPUT`）：负升温速率、目标温度低于当前温度、升温段数 $> 8$、总时长 $> 14400\text{ s}$、组分缺少 van 't Hoff 参数（`缺参数、不可算`）、`NaN`/`Inf` 或越界参数。
