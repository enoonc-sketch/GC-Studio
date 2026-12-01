# API 契约：P6.3 虚拟 GC 剩余物理耦合运行

## 1. 与 P6.2 的差异清单

1. `POST /api/v1/instrument` 与 `POST /api/v1/instrument/runs`：
   - `pressure` 新增 `mode`（`"PRESSURE"` 默认 / `"FLOW"` 恒流）与 `target_mass_flow_kg_s`（`FLOW` 模式必填 `> 0`）。
   - `tcd` / `fid` 新增 `lag_tau_s`（默认 `10.0 s`，须 `> 0`）。
   - `simulation` 新增 `axial_gradient_k_per_m`（$\text{K/m}$，默认 `0`，可为负，须有限且保证全程 $T(z,t) > 0$）。
   - `POST /api/v1/instrument/runs` 的 `201 Created` 响应 `oven_trajectory` 新增 `actual_tcd_temp_k` 与 `actual_fid_temp_k` 两列等长数组。
2. `GET /api/v1/instrument/runs/{id}`、列表端点及其他端点保持不变。

## 2. `POST /api/v1/instrument/runs` 响应示例（`201 Created` 节选）

    {
      "request_id": "req-inst-run-p63",
      "ok": true,
      "data": {
        "id": "irun-0102030405060708",
        "instrument_id": "default-gc",
        "status": "READY",
        "metrics": {
          "max_temp_deviation_k": 0.42,
          "rmse_temp_deviation_k": 0.18,
          "settling_time_s": 0.0,
          "max_pressure_deviation_pa": 120.5,
          "rmse_pressure_deviation_pa": 48.2,
          "cooling_duration_s": 42.0
        },
        "peaks_summary": [],
        "events": [],
        "created_at": "2026-12-01T00:00:00.000000Z",
        "detector_type": "TCD",
        "response_unit": "mol/mol",
        "time_s": [0.0, 0.05, 0.1],
        "response": [0.0, 0.001, 0.0],
        "oven_trajectory": {
          "time_s": [0.0, 1.0, 2.0],
          "setpoint_temp_k": [353.15, 353.15, 353.15],
          "actual_temp_k": [353.15, 353.15, 353.15],
          "actual_pressure_pa": [174889.32, 174889.32, 174889.32],
          "actual_tcd_temp_k": [473.15, 473.15, 473.15],
          "actual_fid_temp_k": [523.15, 523.15, 523.15]
        }
      }
    }

## 3. 错误码表（含新增模式/质量流/梯度类 400）

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | `pressure.mode` 非 `PRESSURE`/`FLOW`、`FLOW` 模式 `target_mass_flow_kg_s <= 0`、`lag_tau_s <= 0`、`axial_gradient_k_per_m` 含 `NaN`/`Inf` 或导致 $T(z,t) \le 0$、就绪检查未通过或实际轨迹非法 |
| `404 Not Found` | `INSTRUMENT_RUN_NOT_FOUND` | 指定的运行 `id` 不存在 |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `501 Not Implemented` | `ENGINE_UNSUPPORTED_OS` | 引擎不可用（Linux 环境未加载 Windows 原生引擎 DLL） |
| `503 Service Unavailable` | `INSTRUMENT_UNAVAILABLE` | 虚拟仪器服务未装配 |
