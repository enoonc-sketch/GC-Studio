# P7.2 通讯实验室：OPC UA 二进制仿真收发设计说明

> 适用范围：纯 Go 本机环回（`127.0.0.1`）最小 OPC UA 二进制服务器与客户端。

## 1. 二进制帧结构与分块规则

OPC UA 二进制帧头固定 8 字节（小端序）：
- `0..2`：消息类型（`HEL`、`ACK`、`OPN`、`MSG`、`ERR`）
- `3`：分块标志（`C` 中间块、`F` 末块）
- `4..7`：帧总长度（`uint32` 小端，含 8 字节头；单帧与拼装后消息上限 `1 MiB`，超限直接断开连接）

接收端按长度字段循环读取并拼接 `C` + `F` 分块，不假设单次 TCP `Read` 为完整帧。

## 2. 安全通道、会话与服务表

- **安全通道**：`OpenSecureChannel` 仅接受 `SecurityPolicy#None` 与 `MessageSecurityMode=None`；其他策略返回 `BadSecurityPolicyRejected`（`0x80150000`）。
- **会话**：`CreateSession` 分配 `SessionId` 与 `AuthenticationToken`；`ActivateSession` 仅接受匿名 `AnonymousIdentityToken`（其他令牌返回 `BadIdentityTokenInvalid` `0x80200000`）；默认 60 s 无活动自动清理；未知会话返回 `BadSessionIdInvalid`（`0x80250000`）。
- **受支持服务**：`Read`（仅 `AttributeId=13`）、`Write`、`Browse`（单层 `HierarchicalReferences`）、`Call`、`CreateSubscription`、`CreateMonitoredItems`、`Publish`、`DeleteSubscriptions`；其余返回 `BadServiceUnsupported`（`0x800B0000`）。

## 3. 地址空间（`ns=2;s=GCStudio`）

| NodeId | BrowseName | 类型 | 读写 | 说明 |
|---|---|---|---|---|
| `ns=2;s=OvenSetpoint` | OvenSetpoint | Double | R/W | 炉温设定值，K，默认 353.15，范围 `(0, 600]` |
| `ns=2;s=OvenActual` | OvenActual | Double | R | 炉温实际值，K，一阶滞后（$\tau=10\text{ s}$） |
| `ns=2;s=PressureSetpoint` | PressureSetpoint | Double | R/W | 进口压力设定值，Pa，默认 60000，范围 `(0, 65535]` |
| `ns=2;s=PressureActual` | PressureActual | Double | R | 进口压力实际值，Pa，一阶滞后（$\tau=2\text{ s}$） |
| `ns=2;s=TcdActual` | TcdActual | Double | R | TCD 实际温度，K，默认 473.15 |
| `ns=2;s=FidActual` | FidActual | Double | R | FID 实际温度，K，默认 523.15 |
| `ns=2;s=RunState` | RunState | UInt32 | R | `0=IDLE 1=READY 2=RUNNING 3=COOLING 4=ABORTED` |
| `ns=2;s=SimulatedTime` | SimulatedTime | Double | R | 模拟时间，s，0.1 s 步进 |
| `ns=2;s=StartRun` | StartRun | Method | 调用 | 无参；`IDLE/READY/ABORTED -> RUNNING`；`RUNNING/COOLING` 返 `BadInvalidArgument` |
| `ns=2;s=AbortRun` | AbortRun | Method | 调用 | 任意运行态 -> `ABORTED`；已完成/已中止幂等成功 |

## 4. 订阅模型

- `CreateSubscription` 钳制发布间隔 $\ge 100\text{ ms}$；`CreateMonitoredItems` 仅支持 `MonitoringMode=Reporting`（采样间隔 $\ge 100\text{ ms}$）。
- 每项队列深度为 `1`（溢出丢弃最旧并记录 `OverflowCount`）；`Publish` 仅返回发生变化的项（带 `SourceTimestamp` 与 `ServerTimestamp`），无变化时递增 `KeepAliveCounter` 并返回空通知。订阅随会话关闭或超时一并删除。

## 5. 诚实分界

- 本批 OPC UA 服务器是实验室独立仿真状态，**不驱动 P6 虚拟仪器、不读写 P6 数据库**，与 Modbus 实验室互相独立。
- 安全策略固定 `None`、匿名登录：**本批不做加密、不做证书、不做用户认证**；生产与真机（如 MAXUM II）必须按厂家手册配置证书、安全策略与地址表，不得编造。
- 本批只验证协议收发、帧处理、读写与订阅，不验证色谱分离计算（属 P6）。
