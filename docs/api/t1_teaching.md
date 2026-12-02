# API 契约：T1 教学模块（引导实验与本地进度）

> 说明：本批仅管理 6 个引导实验目录与本地 SQLite 学习进度，不修改 M0–M2 引擎接口，不联网、不上传进度。

## 1. 端点一览

1. `GET /api/v1/teaching/labs` — 返回 6 个引导实验列表（固定顺序 T1.1 → T1.6）
2. `POST /api/v1/teaching/progress` — 记录一次学习进度（`status` 仅允许 `started` 或 `completed`），返回 `201 Created`
3. `GET /api/v1/teaching/progress` — 返回全部 6 个实验的最新状态与时间戳（未开始标 `not_started`）

## 2. 请求与响应示例

### `POST /api/v1/teaching/progress` -> `201 Created`

请求体：

    {
      "lab_id": "t1-1-dead-time",
      "status": "completed"
    }

响应：

    {
      "request_id": "req-teach-01",
      "ok": true,
      "data": {
        "id": "tp-0102030405060708",
        "lab_id": "t1-1-dead-time",
        "status": "completed",
        "created_at": "2026-12-02T00:00:00.000000Z"
      }
    }

## 3. 错误码表

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | `status` 非 `started` / `completed` |
| `404 Not Found` | `TEACHING_LAB_NOT_FOUND` | `lab_id` 不在 T1.1–T1.6 目录内 |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `503 Service Unavailable` | `TEACHING_UNAVAILABLE` | 教学服务未装配 |
