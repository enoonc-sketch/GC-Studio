# API 契约：P8.2 本地 AI 模型故障预测

> 说明：`POST /api/v1/diagnosis/predict` 与 `POST /api/v1/diagnosis/analyze` 共享同一取数路径，不修改 `analyze` 的任何输出；模型是参照，规则引擎是裁决。

## 1. 端点：`POST /api/v1/diagnosis/predict`

请求体与 `/api/v1/diagnosis/analyze` 相同（`chromatogram_id` + 可选 `simulation` / `run_id` / `blank_chromatogram_id`）。

响应（`200 OK`）：

    {
      "request_id": "req-pred-01",
      "ok": true,
      "data": {
        "probabilities": [
          {"fault_code": "PEAK_TAILING", "probability": 0.912},
          {"fault_code": "NO_FAULT", "probability": 0.041}
        ],
        "top_class": "PEAK_TAILING",
        "top_probability": 0.912,
        "missing_features": ["shift_pct", "ghost_sigma", "oven_dev", "pressure_dev"],
        "agreement": {
          "status": "agree",
          "rule_top_fault": "PEAK_TAILING",
          "note": "模型输出为合成数据训练的规则平滑插值，仅供参照，不一致时以规则引擎结论为准。模型未见缺失对照（[shift_pct ghost_sigma oven_dev pressure_dev]），相关类别概率不可信。"
        }
      }
    }

`agreement.status` 取值：`agree`（模型 top 类与规则最高严重度结论一致）、`disagree`（不一致）、`no_rule_finding`（规则未报异常但模型 top 类非 `NO_FAULT`）。

## 2. 错误码表

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | `chromatogram_id` 为空等参数非法 |
| `404 Not Found` | `DIAGNOSIS_NOT_FOUND` | 指定的色谱图、空白色谱图或 P6 运行不存在 |
| `404 Not Found` | `PEAKS_NOT_ANALYZED` | 目标色谱图或空白色谱图尚未执行峰分析 |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `503 Service Unavailable` | `MODEL_UNAVAILABLE` | 内嵌 ONNX 模型未加载、校验失败或留出集准确率低于 90% |
| `503 Service Unavailable` | `DIAGNOSIS_UNAVAILABLE` | 诊断服务未装配 |
