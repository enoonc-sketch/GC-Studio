# API 契约：P5.1 实测谱图 CSV 导入与峰分析

- **实现位置**：纯 Go 服务实现，不调用 C++ 引擎（Linux 与 Windows 行为一致）。
- **错误格式**：全部非法输入返回 `400` 统一 JSON 信封，中文消息遵循“错在哪—为什么—正确范围”三段式。

## 端点一览

1. `POST /api/v1/data/import-csv`（`multipart/form-data`，字段名 `file`，上限 `10 MB`）
2. `GET /api/v1/data/chromatograms`（列表：`id`、`filename`、`imported_at`、`n_points`、`time_min_s`、`time_max_s`、`analyzed_at`）
3. `GET /api/v1/data/chromatograms/{id}`（元数据 + 采样点，单次上限 `50,000` 行）
4. `POST /api/v1/data/chromatograms/{id}/analyze`（执行峰检测与积分并落库，返回峰列表）
5. `GET /api/v1/data/chromatograms/{id}/peaks`（读取已存峰分析结果；未分析返回 `404`，已分析零峰返回 `200` 空列表）

## 响应示例（`POST /api/v1/data/chromatograms/{id}/analyze` -> `200 OK`）

```json
{
  "request_id": "req-1122334455667788",
  "ok": true,
  "data": {
    "chromatogram_id": "chr-0102030405060708",
    "noise_sigma": 0.012,
    "peak_count": 1,
    "analyzed_at": "2026-11-30T12:00:00Z",
    "peaks": [
      {
        "id": "chr-0102030405060708-pk-01",
        "chromatogram_id": "chr-0102030405060708",
        "peak_index": 1,
        "t_r_s": 60.0,
        "start_time_s": 50.0,
        "end_time_s": 70.0,
        "peak_height": 50.0,
        "peak_area": 250.66,
        "peak_width_half_s": 4.71,
        "asymmetry_factor_as": 1.0,
        "overlapped": false,
        "noise_sigma": 0.012,
        "analyzed_at": "2026-11-30T12:00:00Z"
      }
    ]
  }
}
```

## 错误码表

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_INPUT` | 文件超 10 MB、缺 `file` 字段、空文件、坏表头、非数字/`NaN`/`Inf`、时间不严格递增、点数 < 2 |
| `404 Not Found` | `CHROMATOGRAM_NOT_FOUND` | 指定的 `{id}` 不存在 |
| `404 Not Found` | `PEAKS_NOT_ANALYZED` | 尚未调用 `analyze` 即查询 `/peaks`（提示先调 `POST /api/v1/data/chromatograms/{id}/analyze`） |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `500 Internal Server Error` | `INTERNAL_ERROR` | 数据库读写或事务提交异常 |
| `503 Service Unavailable` | `DATA_UNAVAILABLE` | 色谱数据服务未装配 |
