# API 契约：P8.1 故障诊断引擎与诊断案例库

> 说明：本批诊断只读取 P5.1 已分析色谱图与可选的 P6 运行记录，**不修改原数据、不持久化诊断结果**。

## 1. 端点一览

1. `POST /api/v1/diagnosis/analyze` — 对已分析色谱图执行 10 条规则诊断，返回 `200 OK` `{findings, skipped}`
2. `GET /api/v1/diagnosis/cases` — 列出 10 条种子案例（按 `fault_code` 升序，含每条的检查建议）
3. `GET /api/v1/diagnosis/cases/{id}` — 查询单条案例详情与检查建议

## 2. 请求与响应示例

### `POST /api/v1/diagnosis/analyze`

请求体：

    {
      "chromatogram_id": "chr-0102030405060708",
      "simulation": [{"component": "Methane", "tr_s": 60.0}],
      "run_id": "irun-0102030405060708",
      "blank_chromatogram_id": "chr-blank-01"
    }

响应（`200 OK`）：

    {
      "request_id": "req-diag-01",
      "ok": true,
      "data": {
        "findings": [
          {
            "fault_code": "PEAK_TAILING",
            "title": "色谱峰拖尾",
            "severity": "warning",
            "description": "峰 #1 在 10% 高度处不对称因子 As=1.800（超过 1.5 阈值）...",
            "confidence": 0.75,
            "evidence": {"peak_index": 1, "asymmetry_factor_as": 1.8}
          }
        ],
        "skipped": []
      }
    }

## 3. 错误码表

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | `chromatogram_id` 为空等参数非法 |
| `404 Not Found` | `DIAGNOSIS_NOT_FOUND` | 指定的色谱图、空白色谱图、P6 运行或案例 `id` 不存在 |
| `404 Not Found` | `PEAKS_NOT_ANALYZED` | 目标色谱图或空白色谱图尚未执行峰分析 |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `503 Service Unavailable` | `DIAGNOSIS_UNAVAILABLE` | 诊断服务未装配 |
