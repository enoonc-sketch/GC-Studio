# API 契约：P6.2 虚拟 GC 实际轨迹耦合运行

## 1. 与 P6.1 的差异清单

1. `POST /api/v1/instrument/runs`：
   - 内部改为调用耦合入口 `ProgrammedPreviewWithTrajectory`，按 PID 实际炉温与实际进口压力轨迹计算色谱图与峰汇总；请求体中 `simulation.inlet_pressure_pa` 在耦合路径下被忽略（压力归仪器配置轨迹所有）。
   - `201 Created` 响应新增 `oven_trajectory` 对象，包含 `time_s`、`setpoint_temp_k`、`actual_temp_k`、`actual_pressure_pa` 四列等长数组（不含功率列）。
   - `RUNNING` 事件文案更新为耦合口径（`按 PID 实际炉温与压力轨迹运行分离（耦合模式，总程序时长 ...）`）。
2. `GET /api/v1/instrument/runs/{id}` 与列表端点：仍不含全量数组（`time_s`、`response`、`oven_trajectory` 均只在 `POST /runs` 同步返回）。
3. `POST /api/v1/simulation/programmed-preview` 及其他 5 个仪器端点保持不变。

## 2. `POST /api/v1/instrument/runs` 响应示例（`201 Created` 节选）

    {
      "request_id": "req-inst-run-p62",
      "ok": true,
      "data": {
        "id": "irun-0102030405060708",
        "instrument_id": "default-gc",
        "status": "READY",
        "metrics": {
          "max_temp_deviation_k": 0.42,
          "rmse_temp_deviation_k": 0.18,
          "settling_time_s": 0.0,
          "max_pressure_deviation_pa": 0.0,
          "rmse_pressure_deviation_pa": 0.0,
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
          "actual_pressure_pa": [151987.5, 151987.5, 151987.5]
        }
      }
    }

## 3. 错误码表（含新增轨迹类 400）

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | PID/压力非法、就绪检查未通过、实际轨迹为空/少于 2 点/未覆盖 `[0, totalDur]`/时间不单调/含 `NaN`/`Inf`/压力低于出口压或过冲超柱耐温 |
| `404 Not Found` | `INSTRUMENT_RUN_NOT_FOUND` | 指定的运行 `id` 不存在 |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `501 Not Implemented` | `ENGINE_UNSUPPORTED_OS` | 引擎不可用（Linux 环境未加载 Windows 原生引擎 DLL） |
| `503 Service Unavailable` | `INSTRUMENT_UNAVAILABLE` | 虚拟仪器服务未装配 |
