# API 契约：P5.2 实测对比与 Markdown 报告导出

- **实现位置**：纯 Go 服务实现，不调用仿真引擎；模拟峰由调用方传入。

## 端点一览

1. `POST /api/v1/data/chromatograms/{id}/compare`
2. `GET /api/v1/data/comparisons/{id}`
3. `GET /api/v1/data/chromatograms/{id}/comparisons`
4. `GET /api/v1/data/chromatograms/{id}/report`

## 请求示例（`POST /api/v1/data/chromatograms/{id}/compare`）

```json
{
  "tolerance_s": 1.0,
  "note": "与等温预览结果对照",
  "simulated_peaks": [
    {
      "component": "Propane",
      "tr_s": 60.0,
      "height": 50.0,
      "area": 250.6628,
      "wh_s": 4.70964
    }
  ]
}
```

## 响应示例（`POST /api/v1/data/chromatograms/{id}/compare` -> `201 Created`）

```json
{
  "request_id": "req-aabbccddeeff0011",
  "ok": true,
  "data": {
    "id": "cmp-0102030405060708",
    "chromatogram_id": "chr-0102030405060708",
    "created_at": "2026-11-30T12:05:00Z",
    "tolerance_s": 1.0,
    "n_measured": 1,
    "n_simulated": 1,
    "n_matched": 1,
    "n_missing": 0,
    "n_extra": 0,
    "mean_abs_dtr_pct": 0.0,
    "max_abs_dtr_pct": 0.0,
    "mean_abs_darea_pct": 0.0,
    "note": "与等温预览结果对照",
    "matches": []
  }
}
```

## 错误码表

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | `tolerance_s <= 0` 或非有限数；`simulated_peaks` 非数组或超 `1000` 峰；组分名为空或数值字段含 `NaN`/`Inf` |
| `404 Not Found` | `CHROMATOGRAM_NOT_FOUND` | 指定的色谱图 `{id}` 或对比 `{id}` 不存在 |
| `404 Not Found` | `PEAKS_NOT_ANALYZED` | 目标色谱图尚未执行峰分析（提示先调用 `analyze`） |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `500 Internal Server Error` | `INTERNAL_ERROR` | 数据库读写或事务提交异常 |
| `503 Service Unavailable` | `DATA_UNAVAILABLE` | 色谱数据服务未装配 |
