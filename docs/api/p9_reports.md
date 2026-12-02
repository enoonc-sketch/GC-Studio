# API 契约：P9 统一报告中心

> 说明：本批为新增统一报告中心端点，**不修改 P5.2 单张色谱图 Markdown 导出端点（`GET /api/v1/data/chromatograms/{id}/report`）**，也不修改任何来源数据。

## 1. 端点一览

1. `POST /api/v1/reports` — 组装并持久化综合报告，返回 `201 Created` `{id, title, kind, created_at}`
2. `GET /api/v1/reports` — 分页列出已生成报告摘要（最新在前，不含全文）
3. `GET /api/v1/reports/{id}` — 查询单份报告元数据、来源清单与 Markdown 全文（`content_md`）
4. `GET /api/v1/reports/{id}/download?format=md|html` — 以附件形式下载 `report-<id>.md`（默认）或 `report-<id>.html`
5. `DELETE /api/v1/reports/{id}` — 删除报告记录（不幂等，重复删除返 `404 REPORT_NOT_FOUND`）

## 2. 请求与响应示例

### `POST /api/v1/reports` -> `201 Created`

请求体：

    {
      "chromatogram_id": "chr-0102030405060708",
      "run_id": "irun-0102030405060708",
      "comparison_id": "cmp-0102030405060708"
    }

响应：

    {
      "request_id": "req-rep-01",
      "ok": true,
      "data": {
        "id": "rep-0102030405060708",
        "title": "GC-Studio 综合分析报告 - sample.csv",
        "kind": "comprehensive",
        "created_at": "2026-12-01T00:00:00.000000Z"
      }
    }

## 3. 错误码表

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | `chromatogram_id` 为空或下载 `format` 非 `md`/`html` |
| `404 Not Found` | `REPORT_NOT_FOUND` | 报告 `id` 不存在（含重复删除），或关联色谱图/运行/对比记录不存在 |
| `404 Not Found` | `PEAKS_NOT_ANALYZED` | 目标色谱图或空白色谱图尚未执行峰分析 |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `503 Service Unavailable` | `REPORTS_UNAVAILABLE` | 报告中心服务未装配 |