# API 契约：P6.4 虚拟 GC 实时同步运行

## 1. 与 P6.2 / P6.3 的差异清单

1. `POST /api/v1/instrument/runs`：
   - 请求体新增可选字段 `time_scale`（默认 `1.0`，须 `0 < time_scale <= 3600`）。
   - 由同步 `201 Created`（返回全量数组）改为异步 **`202 Accepted`**，返回 `{id, instrument_id, status: "RUNNING", time_scale, estimated_duration_s}`。
   - 仪器已有活跃运行时返回 `409 INSTRUMENT_BUSY`。
2. `GET /api/v1/instrument/runs/{id}`：
   - 运行中（`RUNNING`）返回 `progress` 字段（`simulated_time_s`、`total_duration_s`、`phase`、`current_temp_k`、`current_pressure_pa`、`current_tcd_temp_k`、`current_fid_temp_k`）。
   - 完成后（`READY`）仍不含全量数组。
3. 新增 `GET /api/v1/instrument/runs/{id}/result`：
   - `READY` 返回 `200 OK` 全量结果（`time_s`、`response`、`oven_trajectory`、`metrics`、`peaks_summary`）。
   - `RUNNING` 返回 `409 RUNNING_NOT_COMPLETE`；`ABORTED` 返回 `409 RUN_NOT_COMPLETE`；未知 id 返回 `404`。
4. `POST /api/v1/instrument/runs/{id}/abort`：支持真正中止正在运行的后台周期，停 ticker、关加热、阀回安全位、不写结果行；已完成/已中止仍幂等返回 `200`。

## 2. 请求与响应示例

### `POST /api/v1/instrument/runs` -> `202 Accepted`

    {
      "request_id": "req-inst-async-01",
      "ok": true,
      "data": {
        "id": "irun-0102030405060708",
        "instrument_id": "default-gc",
        "status": "RUNNING",
        "time_scale": 60.0,
        "estimated_duration_s": 5.7167
      }
    }

### `GET /api/v1/instrument/runs/{id}`（运行中 `200 OK` 节选）

    {
      "request_id": "req-inst-prog-01",
      "ok": true,
      "data": {
        "id": "irun-0102030405060708",
        "instrument_id": "default-gc",
        "status": "RUNNING",
        "progress": {
          "simulated_time_s": 45.0,
          "total_duration_s": 300.0,
          "phase": "RUNNING",
          "current_temp_k": 355.65,
          "current_pressure_pa": 151987.5,
          "current_tcd_temp_k": 473.15,
          "current_fid_temp_k": 523.15
        }
      }
    }

### `GET /api/v1/instrument/runs/{id}/result`（完成后 `200 OK` 节选）

    {
      "request_id": "req-inst-res-01",
      "ok": true,
      "data": {
        "run_id": "irun-0102030405060708",
        "detector_type": "TCD",
        "response_unit": "mol/mol",
        "time_s": [0.0, 0.05, 0.1],
        "response": [0.0, 0.001, 0.0],
        "oven_trajectory": {
          "time_s": [0.0, 1.0, 2.0],
          "setpoint_temp_k": [353.15, 353.15, 353.15],
          "actual_temp_k": [353.15, 353.15, 353.15],
          "actual_pressure_pa": [151987.5, 151987.5, 151987.5],
          "actual_tcd_temp_k": [473.15, 473.15, 473.15],
          "actual_fid_temp_k": [523.15, 523.15, 523.15]
        },
        "metrics": {},
        "peaks_summary": []
      }
    }

## 3. 错误码表

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | `time_scale <= 0` / `NaN` / `> 3600`、PID/压力/梯度非法或启动前就绪检查未通过 |
| `404 Not Found` | `INSTRUMENT_RUN_NOT_FOUND` | 指定的运行 `id` 不存在 |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `409 Conflict` | `INSTRUMENT_BUSY` | 已有 `RUNNING` 运行正在执行时再次启动运行 |
| `409 Conflict` | `RUNNING_NOT_COMPLETE` | 运行仍处于 `RUNNING` 时查询 `/result` |
| `409 Conflict` | `RUN_NOT_COMPLETE` | 运行处于 `ABORTED` 等未正常完成状态时查询 `/result` |
| `501 Not Implemented` | `ENGINE_UNSUPPORTED_OS` | 引擎不可用（Linux 环境未加载 Windows 原生引擎 DLL） |
| `503 Service Unavailable` | `INSTRUMENT_UNAVAILABLE` | 虚拟仪器服务未装配 |
