package comms

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	MBAPHeaderLen   = 7
	ModbusProtoID   = 0x0000
	DefaultUnitID   = 0x01
	MaxModbusPDULen = 253

	FCReadCoils              byte = 0x01
	FCReadHoldingRegisters   byte = 0x03
	FCWriteSingleCoil        byte = 0x05
	FCWriteSingleRegister    byte = 0x06
	FCWriteMultipleRegisters byte = 0x10

	ExcIllegalFunction    byte = 0x01
	ExcIllegalDataAddress byte = 0x02
	ExcIllegalDataValue   byte = 0x03

	MaxReadRegisters  = 125
	MaxWriteRegisters = 123
	MaxReadCoils      = 2000

	RegOvenSetpoint     uint16 = 40001
	RegOvenActual       uint16 = 40002
	RegPressureSetpoint uint16 = 40003
	RegPressureActual   uint16 = 40004
	RegTCDTempActual    uint16 = 40005
	RegFIDTempActual    uint16 = 40006
	RegRunStateCode     uint16 = 40007
	RegSimTimeDeciS     uint16 = 40008

	CoilStartRun    uint16 = 1
	CoilAbortRun    uint16 = 2
	CoilInjectValve uint16 = 3
	CoilSwitchValve uint16 = 4

	RegCount  = 8
	CoilCount = 4

	SlaveStateIdle    uint16 = 0
	SlaveStateReady   uint16 = 1
	SlaveStateRunning uint16 = 2
	SlaveStateCooling uint16 = 3
	SlaveStateAborted uint16 = 4
)

var (
	ErrInvalidInput      = errors.New("通讯实验室参数无效")
	ErrSessionNotFound   = errors.New("通讯会话不存在")
	ErrSessionLimit      = errors.New("通讯会话数量已达上限")
	ErrAlreadyRunning    = errors.New("从站当前已在运行中")
	ErrWriteVerifyFailed = errors.New("写后读回校验不一致")
	ErrCommsIO           = errors.New("Modbus TCP 通讯失败")
	ErrModbusException   = errors.New("Modbus 从站协议异常")
)

func invalidFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrInvalidInput, detail, why, validRange)
}

func modbusExcFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrModbusException, detail, why, validRange)
}

func commsIOFmt(detail, why, validRange string) error {
	return fmt.Errorf("%w: %s：%s；正确范围：%s", ErrCommsIO, detail, why, validRange)
}

// SlaveStateName returns the Chinese display name for a slave state code.
func SlaveStateName(code uint16) string {
	switch code {
	case SlaveStateIdle:
		return "IDLE（空闲）"
	case SlaveStateReady:
		return "READY（就绪）"
	case SlaveStateRunning:
		return "RUNNING（运行中）"
	case SlaveStateCooling:
		return "COOLING（降温中）"
	case SlaveStateAborted:
		return "ABORTED（已中止）"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", code)
	}
}

// ExceptionMessage translates a Modbus exception code into a 3-part Chinese explanation.
func ExceptionMessage(fc, exc byte) error {
	switch exc {
	case ExcIllegalFunction:
		return modbusExcFmt(
			fmt.Sprintf("从站拒绝功能码 0x%02X（异常码 0x01 非法功能）", fc),
			"仿真从站仅实现功能码 01/03/05/06/16",
			"0x01、0x03、0x05、0x06 或 0x10",
		)
	case ExcIllegalDataAddress:
		return modbusExcFmt(
			fmt.Sprintf("功能码 0x%02X 访问非法地址（异常码 0x02 非法数据地址）", fc),
			"目标寄存器或线圈超出映射表范围或为只读寄存器",
			"保持寄存器 40001–40008（可写 40001、40003）；线圈 00001–00004",
		)
	case ExcIllegalDataValue:
		return modbusExcFmt(
			fmt.Sprintf("功能码 0x%02X 携带非法数据值（异常码 0x03 非法数据值）", fc),
			"读写数量为 0/超限或线圈值非 0x0000/0xFF00",
			"读寄存器 1–125、写寄存器 1–123、读线圈 1–2000、写线圈 0x0000/0xFF00",
		)
	default:
		return modbusExcFmt(
			fmt.Sprintf("功能码 0x%02X 返回异常码 0x%02X", fc, exc),
			"从站处理请求时报告协议异常",
			"标准 Modbus TCP 合法请求",
		)
	}
}

// MBAPFrame represents one Modbus TCP Application Data Unit (MBAP header + PDU).
type MBAPFrame struct {
	TransactionID uint16
	ProtocolID    uint16
	UnitID        byte
	PDU           []byte
}

// EncodeMBAPFrame encodes an MBAPFrame into wire bytes (big-endian).
func EncodeMBAPFrame(f MBAPFrame) []byte {
	length := uint16(1 + len(f.PDU))
	buf := make([]byte, MBAPHeaderLen+len(f.PDU))
	binary.BigEndian.PutUint16(buf[0:2], f.TransactionID)
	binary.BigEndian.PutUint16(buf[2:4], f.ProtocolID)
	binary.BigEndian.PutUint16(buf[4:6], length)
	buf[6] = f.UnitID
	copy(buf[7:], f.PDU)
	return buf
}

// ReadMBAPFrame reads exactly one complete MBAP frame from r, handling TCP sticky/partial reads.
// Returns an error if protocol ID != 0 or length field is invalid.
func ReadMBAPFrame(r io.Reader) (MBAPFrame, error) {
	var hdr [MBAPHeaderLen]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return MBAPFrame{}, err
	}
	tid := binary.BigEndian.Uint16(hdr[0:2])
	pid := binary.BigEndian.Uint16(hdr[2:4])
	length := binary.BigEndian.Uint16(hdr[4:6])
	unitID := hdr[6]

	if pid != ModbusProtoID {
		return MBAPFrame{}, fmt.Errorf("invalid MBAP protocol ID: %d", pid)
	}
	if length < 2 || int(length)-1 > MaxModbusPDULen {
		return MBAPFrame{}, fmt.Errorf("invalid MBAP length: %d", length)
	}

	pdu := make([]byte, int(length)-1)
	if _, err := io.ReadFull(r, pdu); err != nil {
		return MBAPFrame{}, err
	}
	return MBAPFrame{
		TransactionID: tid,
		ProtocolID:    pid,
		UnitID:        unitID,
		PDU:           pdu,
	}, nil
}
