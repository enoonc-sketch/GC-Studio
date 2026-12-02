package opcua

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"time"
)

const (
	FrameHeaderLen  = 8
	MaxFrameBytes   = 1 << 20 // 1 MiB
	MaxMessageBytes = 1 << 20

	MsgTypeHello = "HEL"
	MsgTypeAck   = "ACK"
	MsgTypeOpen  = "OPN"
	MsgTypeMsg   = "MSG"
	MsgTypeError = "ERR"

	ChunkFinal        byte = 'F'
	ChunkIntermediate byte = 'C'

	SecurityPolicyNone = "http://opcfoundation.org/UA/SecurityPolicy#None"
	SecurityModeNone   = uint32(1)

	IdentityAnonymous = uint32(0)

	// Standard OPC UA StatusCodes.
	StatusGood                      uint32 = 0x00000000
	StatusBadServiceUnsupported     uint32 = 0x800B0000
	StatusBadSecurityPolicyRejected uint32 = 0x80150000
	StatusBadIdentityTokenInvalid   uint32 = 0x80200000
	StatusBadSessionIdInvalid       uint32 = 0x80250000
	StatusBadNodeIdUnknown          uint32 = 0x80340000
	StatusBadAttributeIdInvalid     uint32 = 0x80350000
	StatusBadTypeMismatch           uint32 = 0x803A0000
	StatusBadNotWritable            uint32 = 0x803B0000
	StatusBadOutOfRange             uint32 = 0x803C0000
	StatusBadInvalidArgument        uint32 = 0x803D0000

	// Standard OPC UA binary service NodeIds.
	SvcOpenSecureChannelReq    uint32 = 446
	SvcOpenSecureChannelResp   uint32 = 449
	SvcCreateSessionReq        uint32 = 461
	SvcCreateSessionResp       uint32 = 464
	SvcActivateSessionReq      uint32 = 467
	SvcActivateSessionResp     uint32 = 470
	SvcCloseSessionReq         uint32 = 473
	SvcCloseSessionResp        uint32 = 476
	SvcBrowseReq               uint32 = 527
	SvcBrowseResp              uint32 = 530
	SvcReadReq                 uint32 = 631
	SvcReadResp                uint32 = 634
	SvcWriteReq                uint32 = 673
	SvcWriteResp               uint32 = 676
	SvcCallReq                 uint32 = 712
	SvcCallResp                uint32 = 715
	SvcCreateMonitoredItemsReq uint32 = 751
	SvcCreateMonitoredItemsRsp uint32 = 754
	SvcCreateSubscriptionReq   uint32 = 787
	SvcCreateSubscriptionResp  uint32 = 790
	SvcPublishReq              uint32 = 826
	SvcPublishResp             uint32 = 829
	SvcDeleteSubscriptionsReq  uint32 = 847
	SvcDeleteSubscriptionsResp uint32 = 850

	// Variant type codes.
	TypeBoolean  byte = 1
	TypeInt32    byte = 6
	TypeUInt32   byte = 7
	TypeDouble   byte = 11
	TypeString   byte = 12
	TypeDateTime byte = 13

	AttrValue uint32 = 13

	NodeClassObject   uint32 = 1
	NodeClassVariable uint32 = 2
	NodeClassMethod   uint32 = 4

	RefTypeHierarchical uint32 = 33
	MonitoringReporting uint32 = 2

	NodeGCStudio         = "ns=2;s=GCStudio"
	NodeOvenSetpoint     = "ns=2;s=OvenSetpoint"
	NodeOvenActual       = "ns=2;s=OvenActual"
	NodePressureSetpoint = "ns=2;s=PressureSetpoint"
	NodePressureActual   = "ns=2;s=PressureActual"
	NodeTcdActual        = "ns=2;s=TcdActual"
	NodeFidActual        = "ns=2;s=FidActual"
	NodeRunState         = "ns=2;s=RunState"
	NodeSimulatedTime    = "ns=2;s=SimulatedTime"
	NodeStartRun         = "ns=2;s=StartRun"
	NodeAbortRun         = "ns=2;s=AbortRun"

	RunStateIdle    uint32 = 0
	RunStateReady   uint32 = 1
	RunStateRunning uint32 = 2
	RunStateCooling uint32 = 3
	RunStateAborted uint32 = 4
)

var (
	ErrInvalidInput      = errors.New("OPC UA 通讯实验室参数无效")
	ErrSessionNotFound   = errors.New("通讯会话不存在")
	ErrSessionLimit      = errors.New("通讯会话数量已达上限")
	ErrAlreadyRunning    = errors.New("OPC UA 服务器当前已在运行中")
	ErrWriteVerifyFailed = errors.New("写后读回校验不一致")
	ErrCommsIO           = errors.New("OPC UA 通讯失败")
	ErrOPCUAStatus       = errors.New("OPC UA 服务端返回错误状态码")
)

func invalidFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrInvalidInput, detail, why, validRange)
}

func commsIOFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrCommsIO, detail, why, validRange)
}

// StatusError carries a standard OPC UA StatusCode with a 3-part Chinese explanation.
type StatusError struct {
	Code    uint32
	Message string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%v: %s", ErrOPCUAStatus, e.Message)
}

func (e *StatusError) Unwrap() error {
	return ErrOPCUAStatus
}

// StatusMessage translates an OPC UA StatusCode into a 3-part Chinese StatusError.
func StatusMessage(code uint32) error {
	switch code {
	case StatusBadServiceUnsupported:
		return &StatusError{Code: code, Message: "不支持的 OPC UA 服务（0x800B0000 BadServiceUnsupported）：本实验室仅实现安全通道、会话、Read/Write/Browse/Call 与订阅服务；正确做法：调用受支持的实验室服务"}
	case StatusBadSecurityPolicyRejected:
		return &StatusError{Code: code, Message: "安全策略被拒绝（0x80150000 BadSecurityPolicyRejected）：本实验室仅支持 SecurityPolicy#None 与 MessageSecurityMode=None；正确做法：使用 None 安全策略连接"}
	case StatusBadIdentityTokenInvalid:
		return &StatusError{Code: code, Message: "身份令牌无效（0x80200000 BadIdentityTokenInvalid）：本实验室仅支持匿名登录（AnonymousIdentityToken）；正确做法：使用匿名身份激活会话"}
	case StatusBadSessionIdInvalid:
		return &StatusError{Code: code, Message: "会话标识无效或已超时（0x80250000 BadSessionIdInvalid）：服务端未找到该 SessionId 或会话已过期清理；正确做法：重新创建并激活会话"}
	case StatusBadNodeIdUnknown:
		return &StatusError{Code: code, Message: "未知节点 NodeId（0x80340000 BadNodeIdUnknown）：目标节点不在 ns=2;s=GCStudio 地址空间中；正确范围：OvenSetpoint/OvenActual/PressureSetpoint/PressureActual/TcdActual/FidActual/RunState/SimulatedTime/StartRun/AbortRun"}
	case StatusBadAttributeIdInvalid:
		return &StatusError{Code: code, Message: "不支持的属性 AttributeId（0x80350000 BadAttributeIdInvalid）：本实验室 Read/Write 仅支持 Value 属性（AttributeId=13）；正确范围：AttributeId=13"}
	case StatusBadTypeMismatch:
		return &StatusError{Code: code, Message: "写入数据类型不匹配（0x803A0000 BadTypeMismatch）：写入的 Variant 类型与节点定义不符；正确做法：Double 节点传浮点数、UInt32 节点传无符号整数"}
	case StatusBadNotWritable:
		return &StatusError{Code: code, Message: "节点为只读属性不可写入（0x803B0000 BadNotWritable）：过程实际值与状态节点由仿真状态机维护；正确范围：仅可写 ns=2;s=OvenSetpoint 与 ns=2;s=PressureSetpoint"}
	case StatusBadOutOfRange:
		return &StatusError{Code: code, Message: "写入数值超出安全范围（0x803C0000 BadOutOfRange）：设定值超出实验室物理与表示上限；正确范围：炉温 0 < T <= 600 K，压力 0 < P <= 65535 Pa"}
	case StatusBadInvalidArgument:
		return &StatusError{Code: code, Message: "方法调用参数或状态非法（0x803D0000 BadInvalidArgument）：当前状态不允许启动或参数不符合方法定义；正确做法：仅在 IDLE/READY/ABORTED 态无参调用 StartRun"}
	default:
		return &StatusError{Code: code, Message: fmt.Sprintf("OPC UA 错误状态码 0x%08X：服务端拒绝本次请求；正确做法：检查请求参数与会话状态", code)}
	}
}

// RunStateName returns the Chinese display name for a run state code.
func RunStateName(code uint32) string {
	switch code {
	case RunStateIdle:
		return "IDLE（空闲）"
	case RunStateReady:
		return "READY（就绪）"
	case RunStateRunning:
		return "RUNNING（运行中）"
	case RunStateCooling:
		return "COOLING（降温中）"
	case RunStateAborted:
		return "ABORTED（已中止）"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", code)
	}
}

// Variant holds a typed OPC UA value (minimal lab subset).
type Variant struct {
	Type     byte
	BoolVal  bool
	Int32    int32
	UInt32   uint32
	Double   float64
	StrVal   string
	StrNull  bool
	DateTime int64 // Windows FILETIME ticks (100ns since 1601-01-01)
}

func DoubleVariant(v float64) Variant { return Variant{Type: TypeDouble, Double: v} }
func UInt32Variant(v uint32) Variant  { return Variant{Type: TypeUInt32, UInt32: v} }
func Int32Variant(v int32) Variant    { return Variant{Type: TypeInt32, Int32: v} }
func BoolVariant(v bool) Variant      { return Variant{Type: TypeBoolean, BoolVal: v} }
func StringVariant(v string) Variant  { return Variant{Type: TypeString, StrVal: v} }

// DateTimeFromTime encodes Go time.Time into OPC UA DateTime (100ns ticks since 1601-01-01 UTC).
func DateTimeFromTime(t time.Time) int64 {
	const epochDiffSecs int64 = 11644473600
	return (t.UTC().Unix()+epochDiffSecs)*10000000 + int64(t.UTC().Nanosecond()/100)
}

// EncodeFrame wraps body with an 8-byte OPC UA binary header (3-byte type + chunkType + LE uint32 length).
func EncodeFrame(msgType string, chunkType byte, body []byte) []byte {
	total := uint32(FrameHeaderLen + len(body))
	buf := make([]byte, total)
	copy(buf[0:3], msgType[:3])
	buf[3] = chunkType
	binary.LittleEndian.PutUint32(buf[4:8], total)
	copy(buf[8:], body)
	return buf
}

// ReadMessage reads one complete OPC UA binary message from r, reassembling C + F chunks.
// Rejects any frame or reassembled message exceeding 1 MiB.
func ReadMessage(r io.Reader) (string, []byte, error) {
	var assembled bytes.Buffer
	var firstType string

	for {
		var hdr [FrameHeaderLen]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return "", nil, err
		}
		msgType := string(hdr[0:3])
		chunkType := hdr[3]
		msgLen := binary.LittleEndian.Uint32(hdr[4:8])

		if msgLen < FrameHeaderLen || msgLen > MaxFrameBytes {
			return "", nil, fmt.Errorf("invalid OPC UA frame length: %d", msgLen)
		}
		if firstType == "" {
			firstType = msgType
		} else if msgType != firstType {
			return "", nil, fmt.Errorf("mismatched chunk message type: %s vs %s", msgType, firstType)
		}

		bodyLen := int(msgLen) - FrameHeaderLen
		if assembled.Len()+bodyLen > MaxMessageBytes {
			return "", nil, fmt.Errorf("reassembled OPC UA message exceeds %d bytes", MaxMessageBytes)
		}
		if bodyLen > 0 {
			chunk := make([]byte, bodyLen)
			if _, err := io.ReadFull(r, chunk); err != nil {
				return "", nil, err
			}
			assembled.Write(chunk)
		}

		switch chunkType {
		case ChunkFinal:
			return firstType, assembled.Bytes(), nil
		case ChunkIntermediate:
			continue
		default:
			return "", nil, fmt.Errorf("unsupported chunk type: %q", chunkType)
		}
	}
}

// --- Binary primitive helpers (little-endian) ---

func writeUint32(w *bytes.Buffer, v uint32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	w.Write(b[:])
}

func writeInt32(w *bytes.Buffer, v int32) {
	writeUint32(w, uint32(v))
}

func writeInt64(w *bytes.Buffer, v int64) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(v))
	w.Write(b[:])
}

func writeFloat64(w *bytes.Buffer, v float64) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], math.Float64bits(v))
	w.Write(b[:])
}

func writeString(w *bytes.Buffer, s string) {
	writeInt32(w, int32(len(s)))
	w.WriteString(s)
}

func writeNullString(w *bytes.Buffer) {
	writeInt32(w, -1)
}

func readUint32(r *bytes.Reader) (uint32, error) {
	var b [4]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:]), nil
}

func readInt32(r *bytes.Reader) (int32, error) {
	u, err := readUint32(r)
	return int32(u), err
}

func readInt64(r *bytes.Reader) (int64, error) {
	var b [8]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return int64(binary.LittleEndian.Uint64(b[:])), nil
}

func readFloat64(r *bytes.Reader) (float64, error) {
	var b [8]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(b[:])), nil
}

func readString(r *bytes.Reader) (string, bool, error) {
	n, err := readInt32(r)
	if err != nil {
		return "", false, err
	}
	if n < 0 {
		return "", true, nil
	}
	if n > MaxFrameBytes {
		return "", false, fmt.Errorf("string length %d exceeds limit", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", false, err
	}
	return string(buf), false, nil
}

// EncodeVariant encodes a Variant in OPC UA binary format.
func EncodeVariant(w *bytes.Buffer, v Variant) error {
	w.WriteByte(v.Type)
	switch v.Type {
	case TypeBoolean:
		if v.BoolVal {
			w.WriteByte(1)
		} else {
			w.WriteByte(0)
		}
	case TypeInt32:
		writeInt32(w, v.Int32)
	case TypeUInt32:
		writeUint32(w, v.UInt32)
	case TypeDouble:
		writeFloat64(w, v.Double)
	case TypeString:
		if v.StrNull {
			writeNullString(w)
		} else {
			writeString(w, v.StrVal)
		}
	case TypeDateTime:
		writeInt64(w, v.DateTime)
	default:
		return fmt.Errorf("unsupported variant type code: %d", v.Type)
	}
	return nil
}

// DecodeVariant decodes a Variant from OPC UA binary format.
func DecodeVariant(r *bytes.Reader) (Variant, error) {
	tc, err := r.ReadByte()
	if err != nil {
		return Variant{}, err
	}
	switch tc {
	case TypeBoolean:
		b, err := r.ReadByte()
		if err != nil {
			return Variant{}, err
		}
		return Variant{Type: TypeBoolean, BoolVal: b != 0}, nil
	case TypeInt32:
		v, err := readInt32(r)
		if err != nil {
			return Variant{}, err
		}
		return Variant{Type: TypeInt32, Int32: v}, nil
	case TypeUInt32:
		v, err := readUint32(r)
		if err != nil {
			return Variant{}, err
		}
		return Variant{Type: TypeUInt32, UInt32: v}, nil
	case TypeDouble:
		v, err := readFloat64(r)
		if err != nil {
			return Variant{}, err
		}
		return Variant{Type: TypeDouble, Double: v}, nil
	case TypeString:
		s, isNull, err := readString(r)
		if err != nil {
			return Variant{}, err
		}
		return Variant{Type: TypeString, StrVal: s, StrNull: isNull}, nil
	case TypeDateTime:
		v, err := readInt64(r)
		if err != nil {
			return Variant{}, err
		}
		return Variant{Type: TypeDateTime, DateTime: v}, nil
	default:
		return Variant{}, fmt.Errorf("unknown variant type code: %d", tc)
	}
}

// --- Handshake & Error Frames ---

type HelloMessage struct {
	ProtocolVersion uint32
	ReceiveBufSize  uint32
	SendBufSize     uint32
	MaxMessageSize  uint32
	MaxChunkCount   uint32
	EndpointURL     string
}

func EncodeHello(h HelloMessage) []byte {
	var buf bytes.Buffer
	writeUint32(&buf, h.ProtocolVersion)
	writeUint32(&buf, h.ReceiveBufSize)
	writeUint32(&buf, h.SendBufSize)
	writeUint32(&buf, h.MaxMessageSize)
	writeUint32(&buf, h.MaxChunkCount)
	writeString(&buf, h.EndpointURL)
	return EncodeFrame(MsgTypeHello, ChunkFinal, buf.Bytes())
}

func DecodeHello(body []byte) (HelloMessage, error) {
	r := bytes.NewReader(body)
	var h HelloMessage
	var err error
	if h.ProtocolVersion, err = readUint32(r); err != nil {
		return h, err
	}
	if h.ReceiveBufSize, err = readUint32(r); err != nil {
		return h, err
	}
	if h.SendBufSize, err = readUint32(r); err != nil {
		return h, err
	}
	if h.MaxMessageSize, err = readUint32(r); err != nil {
		return h, err
	}
	if h.MaxChunkCount, err = readUint32(r); err != nil {
		return h, err
	}
	if h.EndpointURL, _, err = readString(r); err != nil {
		return h, err
	}
	return h, nil
}

func EncodeAck(version, recvBuf, sendBuf, maxMsg, maxChunks uint32) []byte {
	var buf bytes.Buffer
	writeUint32(&buf, version)
	writeUint32(&buf, recvBuf)
	writeUint32(&buf, sendBuf)
	writeUint32(&buf, maxMsg)
	writeUint32(&buf, maxChunks)
	return EncodeFrame(MsgTypeAck, ChunkFinal, buf.Bytes())
}

func EncodeError(code uint32, reason string) []byte {
	var buf bytes.Buffer
	writeUint32(&buf, code)
	writeString(&buf, reason)
	return EncodeFrame(MsgTypeError, ChunkFinal, buf.Bytes())
}

func DecodeError(body []byte) (uint32, string, error) {
	r := bytes.NewReader(body)
	code, err := readUint32(r)
	if err != nil {
		return 0, "", err
	}
	reason, _, err := readString(r)
	if err != nil {
		return 0, "", err
	}
	return code, reason, nil
}

// --- SecureChannel & Service Envelope ---

// RequestHeader carries session authentication token, timestamp, and echoed RequestHandle.
type RequestHeader struct {
	AuthToken     uint32
	Timestamp     int64
	RequestHandle uint32
}

// ResponseHeader carries timestamp, echoed RequestHandle, and OPC UA ServiceResult.
type ResponseHeader struct {
	Timestamp     int64
	RequestHandle uint32
	ServiceResult uint32
}

func writeRequestHeader(w *bytes.Buffer, h RequestHeader) {
	writeUint32(w, h.AuthToken)
	writeInt64(w, h.Timestamp)
	writeUint32(w, h.RequestHandle)
}

func readRequestHeader(r *bytes.Reader) (RequestHeader, error) {
	var h RequestHeader
	var err error
	if h.AuthToken, err = readUint32(r); err != nil {
		return h, err
	}
	if h.Timestamp, err = readInt64(r); err != nil {
		return h, err
	}
	if h.RequestHandle, err = readUint32(r); err != nil {
		return h, err
	}
	return h, nil
}

func writeResponseHeader(w *bytes.Buffer, h ResponseHeader) {
	writeInt64(w, h.Timestamp)
	writeUint32(w, h.RequestHandle)
	writeUint32(w, h.ServiceResult)
}

func readResponseHeader(r *bytes.Reader) (ResponseHeader, error) {
	var h ResponseHeader
	var err error
	if h.Timestamp, err = readInt64(r); err != nil {
		return h, err
	}
	if h.RequestHandle, err = readUint32(r); err != nil {
		return h, err
	}
	if h.ServiceResult, err = readUint32(r); err != nil {
		return h, err
	}
	return h, nil
}

// BrowseResult describes one child node returned by Browse.
type BrowseResult struct {
	NodeID     string `json:"node_id"`
	BrowseName string `json:"browse_name"`
	NodeClass  uint32 `json:"node_class"`
}

// DataChangeItem carries one monitored value change from Publish.
type DataChangeItem struct {
	ClientHandle    uint32
	NodeID          string
	Value           Variant
	SourceTimestamp int64
	ServerTimestamp int64
	OverflowCount   uint32
}
