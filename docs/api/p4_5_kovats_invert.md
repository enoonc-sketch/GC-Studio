# API 契约：`POST /api/v1/simulation/kovats-invert`（P4.5）

- **用途**：由目标 Kovats 指数（等温）或 LRI 指数（程序升温）与同一柱、同一条件下的实测正构烷烃标尺反推保留时间。
- **执行路径说明**：HTTP 路径为 Go 侧同源纯算术实现，不调用 C++ 引擎（因此在 Linux 与 Windows 上有效请求均直接返回 `200 OK`）；引擎导出 `gc_p4_kovats_invert` / `gc_p4_lri_invert` 供 Windows DLL 直接调用与绑定测试，两者参考算例数值逐位一致。
- **特性**：纯计算、**不落库**；严禁外推（超出标尺返回 `400` 标注 `超出标尺范围、不可算`，缺标尺返回 `400` 标注 `缺标尺、不可算`）。

## 请求体（JSON，SI 单位）

### 等温模式（`mode = "isothermal"`）
```json
{
  "mode": "isothermal",
  "target_index": 1050.0,
  "dead_time_s": 60.0,
  "column_id": "col-04",
  "alkane_ladder": [
    { "carbon_number": 10, "adjusted_tr_s": 100.0 },
    { "carbon_number": 11, "adjusted_tr_s": 200.0 }
  ]
}
```

### 程序升温模式（`mode = "programmed"`）
```json
{
  "mode": "programmed",
  "target_index": 1025.0,
  "column_id": "col-04",
  "alkane_ladder": [
    { "carbon_number": 10, "tr_s": 300.0 },
    { "carbon_number": 11, "tr_s": 360.0 }
  ]
}
```

## 成功响应示例（`200 OK`）

```json
{
  "request_id": "req-9a8b7c6d5e4f3a2b",
  "ok": true,
  "data": {
    "mode": "isothermal",
    "column_id": "col-04",
    "target_index": 1050.0,
    "lower_carbon_n": 10,
    "upper_carbon_n1": 11,
    "interpolation_fraction": 0.5,
    "dead_time_s": 60.0,
    "adjusted_retention_time_s": 141.4213562373095,
    "retention_time_s": 201.4213562373095,
    "stationary_phase_note": "反推结果仅对标尺所测的同一根色谱柱与同一操作条件有效（Kovats/LRI 指数具有固定相相关性）。"
  }
}
```

## 错误响应（统一 JSON 信封）

| HTTP 状态码 | 错误码 (`error.code`) | 触发场景与说明 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | `mode` 非 `isothermal`/`programmed`；`target_index < 100` 或含 `NaN`/`Inf`；等温缺少 `dead_time_s` 或 `dead_time_s < 0`；标尺少于 2 点（标注 `缺标尺、不可算`）；标尺碳数或保留时间未严格递增；目标指数落在标尺区间外或缺少相邻碳数对（标注 `超出标尺范围、不可算`） |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 使用非 `POST` 方法请求该端点 |
| `503 Service Unavailable` | `SIMULATION_UNAVAILABLE` | 仿真服务未装配 |
