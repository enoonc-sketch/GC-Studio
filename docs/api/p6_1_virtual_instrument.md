# API 契约：P6.1 虚拟 GC 仪器与运行周期

- **诚实分界**：`POST /api/v1/instrument/runs` 返回的色谱图由 `ProgrammedPreview` 按设定温度程序算出，PID 实际轨迹用于偏差指标；快算同步返回，不按真实墙钟等待。
- **全量数组说明**：`POST /api/v1/instrument/runs` 返回全量 `time_s` / `response` 数组；`GET /api/v1/instrument/runs/{id}` 与列表端点仅返回状态、事件时间线、偏差指标与 `peaks_summary`，不含全量数组。
- **幂等中止**：对已完成（`READY`）或已中止（`ABORTED`）的运行再次调用 `POST /api/v1/instrument/runs/{id}/abort` 返回 `200 OK` 与当前状态，不报错。

## 端点一览

1. `POST /api/v1/instrument` — 创建/更新虚拟仪器配置
2. `GET /api/v1/instrument` — 获取当前仪器状态快照（炉温、压力、阀位、检测器、就绪标志）
3. `POST /api/v1/instrument/runs` — 启动一次运行并同步返回完整结果
4. `GET /api/v1/instrument/runs` — 列出历史运行（按创建时间倒序）
5. `GET /api/v1/instrument/runs/{id}` — 查询单次运行（不含全量谱图数组）
6. `POST /api/v1/instrument/runs/{id}/abort` — 中止运行

## 请求与响应示例

### 1. `POST /api/v1/instrument`（创建/更新仪器配置）

请求体：

    {
      "id": "default-gc",
      "oven": {
        "setpoint_temp_k": 353.15,
        "current_temp_k": 353.15,
        "pid_kp": 2.0,
        "pid_ki": 0.05,
        "pid_kd": 0.5,
        "k_heat": 20.0,
        "k_loss": 4.0,
        "heat_capacity_c": 200.0,
        "ambient_temp_k": 298.15,
        "temp_tolerance_k": 1.0,
        "dt_s": 1.0
      },
      "pressure": {
        "setpoint_pa": 151987.5,
        "current_pa": 151987.5,
        "lag_tau_s": 2.0,
        "tolerance_pa": 500.0
      },
      "injection_valve": "LOAD",
      "switching_valve": "NORMAL",
      "tcd": {
        "enabled": true,
        "setpoint_temp_k": 473.15,
        "current_temp_k": 473.15,
        "temp_tolerance_k": 2.0
      },
      "fid": {
        "enabled": false,
        "setpoint_temp_k": 523.15,
        "current_temp_k": 523.15,
        "temp_tolerance_k": 2.0
      }
    }

响应（`200 OK`）：

    {
      "request_id": "req-inst-cfg-01",
      "ok": true,
      "data": {
        "id": "default-gc",
        "state": "READY",
        "oven_temp_k": 353.15,
        "oven_setpoint_k": 353.15,
        "pressure_pa": 151987.5,
        "pressure_setpoint_pa": 151987.5,
        "injection_valve": "LOAD",
        "switching_valve": "NORMAL",
        "tcd": {
          "enabled": true,
          "setpoint_temp_k": 473.15,
          "current_temp_k": 473.15,
          "ready": true
        },
        "fid": {
          "enabled": false,
          "setpoint_temp_k": 523.15,
          "current_temp_k": 523.15,
          "ready": false
        },
        "ready": true,
        "not_ready_reasons": []
      }
    }

### 2. `GET /api/v1/instrument`（当前状态快照）

响应（`200 OK`）：格式同上 `POST /api/v1/instrument` 返回的 `InstrumentStatusSnapshot`。

### 3. `POST /api/v1/instrument/runs`（启动一次运行）

请求体：

    {
      "inject_time_s": 1.0,
      "standby_temp_k": 353.15,
      "simulation": {
        "column": {
          "column_length_m": 30.0,
          "inner_diameter_m": 0.00025,
          "linear_velocity_m_s": 0.3,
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
            "name": "Methane",
            "capacity_factor": 0.5,
            "peak_area_mole_fraction_s": 0.02,
            "molar_mass_kg_mol": 0.01604,
            "thermal_cond_w_m_k": 0.034,
            "effective_carbon_number": 1.0,
            "van_t_hoff": {
              "has_params": true,
              "ref_temp_k": 373.15,
              "ref_k_prime": 0.5,
              "delta_h_j_per_mol": 15000.0
            }
          }
        ],
        "sampling": {
          "start_time_s": 0.0,
          "end_time_s": 120.0,
          "sample_interval_s": 0.05
        },
        "detector": {
          "type": "TCD",
          "tcd_sensitivity_per_w_m_k": 2.0,
          "saturation_limit_mol_mol": 1.0
        },
        "temperature_program": {
          "initial_temp_k": 353.15,
          "initial_hold_s": 30.0,
          "ramps": [
            {
              "ramp_rate_k_per_min": 10.0,
              "target_temp_k": 393.15
            }
          ],
          "final_hold_s": 30.0
        }
      }
    }

响应（`201 Created`，含全量 `time_s` 与 `response` 数组）：

    {
      "request_id": "req-inst-run-01",
      "ok": true,
      "data": {
        "id": "irun-0102030405060708",
        "instrument_id": "default-gc",
        "status": "READY",
        "temperature_program": {
          "initial_temp_k": 353.15,
          "initial_hold_s": 30.0,
          "ramps": [
            { "ramp_rate_k_per_min": 10.0, "target_temp_k": 393.15 }
          ],
          "final_hold_s": 30.0
        },
        "metrics": {
          "max_temp_deviation_k": 0.42,
          "rmse_temp_deviation_k": 0.18,
          "settling_time_s": 0.0,
          "max_pressure_deviation_pa": 0.0,
          "rmse_pressure_deviation_pa": 0.0,
          "cooling_duration_s": 42.0
        },
        "peaks_summary": [
          {
            "name": "Methane",
            "retention_time_s": 142.5,
            "elution_temp_k": 371.9,
            "k_prime_at_elution": 0.48,
            "sigma_s": 0.45,
            "peak_width_base_s": 1.8,
            "peak_width_half_s": 1.06,
            "peak_height_signal": 0.0177,
            "integrated_area": 0.02
          }
        ],
        "events": [
          { "seq": 1, "sim_time_s": 0.0, "recorded_at": "2026-12-01T00:00:00.000001Z", "event": "READY", "detail": "启动前就绪检查通过（炉温、压力、检测器、进样阀 LOAD、切换阀 NORMAL）" },
          { "seq": 2, "sim_time_s": 0.0, "recorded_at": "2026-12-01T00:00:00.000002Z", "event": "INJECT", "detail": "进样阀切换至 INJECT，保持 1.000 s 后回位 LOAD" },
          { "seq": 3, "sim_time_s": 1.0, "recorded_at": "2026-12-01T00:00:00.000003Z", "event": "RUNNING", "detail": "按设定温度程序运行分离（总程序时长 300.000 s，快算模式）" },
          { "seq": 4, "sim_time_s": 301.0, "recorded_at": "2026-12-01T00:00:00.000004Z", "event": "COOLING", "detail": "加热关闭，降温至待机温度 353.15 K（耗时 42.000 s）" },
          { "seq": 5, "sim_time_s": 343.0, "recorded_at": "2026-12-01T00:00:00.000005Z", "event": "READY", "detail": "降温完成（当前炉温 353.15 K，实际压力 151987.5 Pa），回到就绪态" }
        ],
        "created_at": "2026-12-01T00:00:00.000000Z",
        "detector_type": "TCD",
        "response_unit": "mol/mol",
        "time_s": [0.0, 0.05, 0.1],
        "response": [0.0, 0.001, 0.0]
      }
    }

### 4. `GET /api/v1/instrument/runs`（历史运行列表）

响应（`200 OK`，按创建时间倒序，不含全量 `time_s`/`response` 数组）：

    {
      "request_id": "req-inst-list-01",
      "ok": true,
      "data": {
        "items": [
          {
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
            "created_at": "2026-12-01T00:00:00.000000Z"
          }
        ],
        "count": 1,
        "limit": 50,
        "offset": 0
      }
    }

### 5. `GET /api/v1/instrument/runs/{id}`（单次运行详情）

响应（`200 OK`，不含全量 `time_s`/`response` 数组）：

    {
      "request_id": "req-inst-get-01",
      "ok": true,
      "data": {
        "id": "irun-0102030405060708",
        "instrument_id": "default-gc",
        "status": "READY",
        "temperature_program": {
          "initial_temp_k": 353.15,
          "initial_hold_s": 30.0,
          "ramps": [
            { "ramp_rate_k_per_min": 10.0, "target_temp_k": 393.15 }
          ],
          "final_hold_s": 30.0
        },
        "metrics": {
          "max_temp_deviation_k": 0.42,
          "rmse_temp_deviation_k": 0.18,
          "settling_time_s": 0.0,
          "max_pressure_deviation_pa": 0.0,
          "rmse_pressure_deviation_pa": 0.0,
          "cooling_duration_s": 42.0
        },
        "peaks_summary": [
          {
            "name": "Methane",
            "retention_time_s": 142.5,
            "elution_temp_k": 371.9,
            "k_prime_at_elution": 0.48,
            "sigma_s": 0.45,
            "peak_width_base_s": 1.8,
            "peak_width_half_s": 1.06,
            "peak_height_signal": 0.0177,
            "integrated_area": 0.02
          }
        ],
        "events": [
          { "seq": 1, "sim_time_s": 0.0, "recorded_at": "2026-12-01T00:00:00.000001Z", "event": "READY", "detail": "启动前就绪检查通过（炉温、压力、检测器、进样阀 LOAD、切换阀 NORMAL）" }
        ],
        "created_at": "2026-12-01T00:00:00.000000Z"
      }
    }

### 6. `POST /api/v1/instrument/runs/{id}/abort`（中止运行 / 幂等）

对已完成（`READY`）或已中止（`ABORTED`）的运行再次调用时，幂等返回 `200 OK` 与当前记录，不报错：

    {
      "request_id": "req-inst-abort-01",
      "ok": true,
      "data": {
        "id": "irun-0102030405060708",
        "instrument_id": "default-gc",
        "status": "READY",
        "events": [
          { "seq": 1, "sim_time_s": 0.0, "recorded_at": "2026-12-01T00:00:00.000001Z", "event": "READY", "detail": "启动前就绪检查通过（炉温、压力、检测器、进样阀 LOAD、切换阀 NORMAL）" }
        ],
        "created_at": "2026-12-01T00:00:00.000000Z"
      }
    }

## 错误码表

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | PID 增益 `<= 0`、温度/压力非法、启动前就绪检查未通过（炉温/压力/检测器/阀位不满足） |
| `404 Not Found` | `INSTRUMENT_RUN_NOT_FOUND` | 指定的运行 `id` 不存在 |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `501 Not Implemented` | `ENGINE_UNSUPPORTED_OS` | 引擎不可用（Linux 环境未加载 Windows 原生引擎 DLL） |
| `503 Service Unavailable` | `INSTRUMENT_UNAVAILABLE` | 虚拟仪器服务未装配 |
