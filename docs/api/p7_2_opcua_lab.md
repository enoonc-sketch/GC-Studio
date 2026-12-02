# API 契约：P7.2 OPC UA 通讯实验室

> 说明：本批为新增 OPC UA 通讯实验室端点，与 P6 虚拟仪器、Modbus 实验室互不耦合；会话仅驻留内存（最多 4 个并发），服务重启后全部清空。

## 1. 端点一览

1. `POST /api/v1/comms/opcua/sessions` — 创建会话（起本机 OPC UA 服务器 + 客户端），返回 `201 Created` `{id, endpoint_url, state}`（默认炉温 `353.15 K`、默认压力 `60000 Pa`）
2. `GET /api/v1/comms/opcua/sessions/{id}` — 查询会话状态与 8 个变量节点快照
3. `POST /api/v1/comms/opcua/sessions/{id}/write` — 写变量节点 `{node_id, value}` 并立即读回校验
4. `POST /api/v1/comms/opcua/sessions/{id}/start` / `/abort` — 调用 `StartRun` / `AbortRun` 方法（`RUNNING`/`COOLING` 期 `start` 返 `409 ALREADY_RUNNING`；`abort` 幂等返 `200`）
5. `DELETE /api/v1/comms/opcua/sessions/{id}` — 停服务器、关连接并删除会话（不幂等，重复删返 `404`）

## 2. 错误码表

| HTTP 状态码 | 错误码 (`error.code`) | 触发条件 |
|---|---|---|
| `400 Bad Request` | `INVALID_JSON` | 请求体不是合法 JSON |
| `400 Bad Request` | `INVALID_INPUT` | 未知节点、只读节点写入、类型不符、超范围（炉温 `> 600 K` / 压力 `> 65535 Pa`）或初始设定值非法 |
| `404 Not Found` | `COMMS_SESSION_NOT_FOUND` | 会话 `id` 不存在或已删除 |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED` | 请求方法不符合端点要求 |
| `409 Conflict` | `SESSION_LIMIT` | 活跃会话数已达上限（4 个） |
| `409 Conflict` | `ALREADY_RUNNING` | 服务器处于 `RUNNING`/`COOLING` 时再次调用 `/start` |
| `500 Internal Server Error` | `WRITE_VERIFY_FAILED` | 写后立即读回值与写入值不一致 |
| `500 Internal Server Error` | `INTERNAL_ERROR` | OPC UA 连接中断、读写超时或底层通讯异常 |
| `503 Service Unavailable` | `COMMS_UNAVAILABLE` | OPC UA 通讯实验室服务未装配 |
