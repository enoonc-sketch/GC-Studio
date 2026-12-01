# API 契约：P7.1 Modbus TCP 通讯实验室

> 说明：本批为新增通讯实验室端点，与 P6 虚拟仪器互不耦合；会话仅驻留内存（最多 4 个并发），服务重启后全部清空。默认压力设定值为 `60000 Pa`，单寄存器 `uint16` 上限为 `65535 Pa`（`151987 Pa` 超出单寄存器表示范围，传值将返回 `400 INVALID_INPUT`）。

## 1. 端点一览

1. `POST /api/v1/comms/modbus/sessions` — 创建会话（起本机从站 + 客户端），返回 `201 Created` `{id, port, state}`（默认炉温 `353.15 K`、默认压力 `60000 Pa`）
2. `GET /api/v1/comms/modbus/sessions/{id}` — 查询会话状态与 8 寄存器 + 4 线圈快照
3. `POST /api/v1/comms/modbus/sessions/{id}/write` — 写寄存器 `{address, values}` 或线圈 `{coil, value}` 并立即读回校验
4. `POST /api/v1/comms/modbus/sessions/{id}/start` / `/abort` — 写启动/中止线圈（已在 `RUNNING` 时 `start` 返 `409 ALREADY_RUNNING`；`abort` 对已完成/已中止幂等返 `200`）
5. `DELETE /api/v1/comms/modbus/sessions/{id}` — 停从站、关连接并删除会话（不幂等，重复删返 `404`）

## 2. 错误码表

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | 寄存器地址超出 `40001–40008`、写只读寄存器、线圈超出 `00001–00004`、压力超出 `0..65535 Pa` 或初始设定值非法 |
| `404 Not Found` | `COMMS_SESSION_NOT_FOUND` | 会话 `id` 不存在或已删除 |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `409 Conflict` | `SESSION_LIMIT` | 活跃会话数已达上限（4 个） |
| `409 Conflict` | `ALREADY_RUNNING` | 从站已在 `RUNNING` 状态时再次调用 `/start` |
| `500 Internal Server Error` | `WRITE_VERIFY_FAILED` | 写后立即读回值与写入值不一致 |
| `500 Internal Server Error` | `INTERNAL_ERROR` | Modbus TCP 连接中断、读写超时或底层通讯异常 |
| `503 Service Unavailable` | `COMMS_UNAVAILABLE` | 通讯实验室服务未装配 |
