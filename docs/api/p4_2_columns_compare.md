# API 契约：`POST /api/v1/columns/compare`（P4.2）

- **用途**：对 1–30 根候选柱执行 P4.1 压力修正 + M0→M1→M2 完整链路仿真比较。
- **特性**：纯计算、**不落库**、不修改实验记录；按请求 `column_ids` 顺序原样返回，**不打分、不排序、不推荐**。

## 请求体（JSON，SI 单位）

```json
{
  "column_ids": ["col-04", "col-17"],
  "experiment_id": "exp-optional-id",
  "input": { "...": "与 POST /api/v1/simulation/preview 相同的 SimulationInput（若传 experiment_id 可省略）" },
  "pressure": {
    "carrier_viscosity_pa_s": 2.3e-5,
    "outlet_pressure_pa": 101325.0,
    "inlet_pressure_pa": 101325.0,
    "outlet_velocity_m_s": 0.30,
    "default_inner_diameter_m": 0.00025
  }
}
```

- `inlet_pressure_pa`、`outlet_velocity_m_s`、`default_inner_diameter_m` 均为可选字段。

## 响应（`200 OK`）

统一信封 `{ "request_id": "...", "ok": true, "data": { "count": 2, "items": [ ... ] } }`，每个 `item` 包含：
- 柱标识与几何：`column_id`、`manufacturer`、`model_name`、`column_type`、`column_length_m`、`inner_diameter_m`
- 适用性：`applicability`（`applicable` | `not_applicable`）、`applicability_reasons`
- 压力与时间：`pressure_drop_pa`、`inlet_pressure_pa`、`outlet_pressure_pa`、`pressure_ratio`、`compressibility_j`、`avg_velocity_m_s`、`dead_time_s`、`total_analysis_time_s`
- 分离与组分：`min_resolution`、`resolutions`、`components`（含 `corrected_retention_time_s`、`adjusted_retention_time_s`、`sigma_s`、`peak_width_base_s`、`integrated_area`）
- 检测器与校验：`detector_type`、`response_unit`、`saturated`、`saturated_count`、`result_checksum`

## 错误响应（统一 JSON 信封）

- `400 Bad Request` (`INVALID_JSON` / `INVALID_INPUT`)：空 `column_ids`、超过 30 根、未知柱 ID、`NaN`/`Inf` 或非法物理参数。
  - `error.message` 统一采用中文三段式说明：**先指明出错字段与约束，再解释物理意义或错误计算后果，最后给出正确取值范围**（错误码与 JSON 信封结构不变）。
- `501` / `503`：引擎未加载或非 Windows 平台（与现有 `/api/v1/simulation/*` 一致）。
