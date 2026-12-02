package comms

import (
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"time"
)

const DefaultModbusTimeout = 2 * time.Second

// ModbusClient is a pure-Go serialized Modbus TCP client without auto-reconnect.
type ModbusClient struct {
	mu      sync.Mutex
	conn    net.Conn
	timeout time.Duration
	tid     uint16
}

// Dial connects to a Modbus TCP server with the specified timeout (default 2 s).
func Dial(addr string, timeout time.Duration) (*ModbusClient, error) {
	if timeout <= 0 {
		timeout = DefaultModbusTimeout
	}
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, commsIOFmt(
			fmt.Sprintf("连接 Modbus TCP 从站 %s 失败", addr),
			fmt.Sprintf("底层 TCP 建连错误（%v）", err),
			"确保本地仿真从站已启动且端口可达",
		)
	}
	return &ModbusClient{
		conn:    conn,
		timeout: timeout,
	}, nil
}

// Close closes the underlying TCP connection.
func (c *ModbusClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil
	}
	err := c.conn.Close()
	c.conn = nil
	return err
}

func (c *ModbusClient) transact(pdu []byte) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil {
		return nil, commsIOFmt("Modbus TCP 连接已关闭", "客户端不做自动重连，连接关闭后无法继续收发", "重新建连或创建新会话")
	}

	c.tid++
	tid := c.tid
	reqFrame := EncodeMBAPFrame(MBAPFrame{
		TransactionID: tid,
		ProtocolID:    ModbusProtoID,
		UnitID:        DefaultUnitID,
		PDU:           pdu,
	})

	_ = c.conn.SetDeadline(time.Now().Add(c.timeout))
	if _, err := c.conn.Write(reqFrame); err != nil {
		return nil, commsIOFmt(
			"发送 Modbus TCP 请求帧失败",
			fmt.Sprintf("连接已断开或写超时（%v）", err),
			"检查从站运行状态并在超时窗口内重试",
		)
	}

	resp, err := ReadMBAPFrame(c.conn)
	if err != nil {
		return nil, commsIOFmt(
			"读取 Modbus TCP 响应帧失败",
			fmt.Sprintf("从站未响应、连接断开或超时（%v）", err),
			"检查从站运行状态并确认响应在超时时间内返回",
		)
	}
	if resp.TransactionID != tid {
		return nil, commsIOFmt(
			fmt.Sprintf("响应事务标识不匹配（期望 %d，收到 %d）", tid, resp.TransactionID),
			"请求与响应帧错位会导致数据归属错误",
			"事务标识须与请求帧严格一致",
		)
	}
	if len(resp.PDU) < 2 {
		return nil, commsIOFmt("响应 PDU 长度不足", "有效 Modbus 响应至少包含功能码与数据字节", "长度 >= 2 字节的合法 PDU")
	}
	reqFC := pdu[0]
	respFC := resp.PDU[0]
	if respFC == (reqFC | 0x80) {
		return nil, ExceptionMessage(reqFC, resp.PDU[1])
	}
	if respFC != reqFC {
		return nil, commsIOFmt(
			fmt.Sprintf("响应功能码不匹配（期望 0x%02X，收到 0x%02X）", reqFC, respFC),
			"功能码不一致说明对端协议实现异常",
			fmt.Sprintf("功能码 0x%02X", reqFC),
		)
	}
	return resp.PDU, nil
}

// ReadHoldingRegisters reads qty 16-bit holding registers starting at 0-based addr.
func (c *ModbusClient) ReadHoldingRegisters(addr, qty uint16) ([]uint16, error) {
	if qty == 0 || qty > MaxReadRegisters {
		return nil, invalidFmt("读取寄存器数量超限", "Modbus 协议单次读保持寄存器上限为 125", "1 到 125")
	}
	pdu := make([]byte, 5)
	pdu[0] = FCReadHoldingRegisters
	binary.BigEndian.PutUint16(pdu[1:3], addr)
	binary.BigEndian.PutUint16(pdu[3:5], qty)

	resp, err := c.transact(pdu)
	if err != nil {
		return nil, err
	}
	byteCount := int(resp[1])
	if byteCount != int(qty)*2 || len(resp) != 2+byteCount {
		return nil, commsIOFmt("读保持寄存器响应字节数不符", "返回字节数与请求寄存器数量不匹配", fmt.Sprintf("%d 字节", int(qty)*2))
	}
	vals := make([]uint16, qty)
	for i := 0; i < int(qty); i++ {
		vals[i] = binary.BigEndian.Uint16(resp[2+i*2 : 4+i*2])
	}
	return vals, nil
}

// WriteSingleRegister writes one 16-bit holding register at 0-based addr.
func (c *ModbusClient) WriteSingleRegister(addr, value uint16) error {
	pdu := make([]byte, 5)
	pdu[0] = FCWriteSingleRegister
	binary.BigEndian.PutUint16(pdu[1:3], addr)
	binary.BigEndian.PutUint16(pdu[3:5], value)
	_, err := c.transact(pdu)
	return err
}

// WriteMultipleRegisters writes values starting at 0-based addr.
func (c *ModbusClient) WriteMultipleRegisters(addr uint16, values []uint16) error {
	if len(values) == 0 || len(values) > MaxWriteRegisters {
		return invalidFmt("写入寄存器数量超限", "Modbus 协议单次写多寄存器上限为 123", "1 到 123")
	}
	qty := uint16(len(values))
	pdu := make([]byte, 6+len(values)*2)
	pdu[0] = FCWriteMultipleRegisters
	binary.BigEndian.PutUint16(pdu[1:3], addr)
	binary.BigEndian.PutUint16(pdu[3:5], qty)
	pdu[5] = byte(len(values) * 2)
	for i, v := range values {
		binary.BigEndian.PutUint16(pdu[6+i*2:8+i*2], v)
	}
	_, err := c.transact(pdu)
	return err
}

// ReadCoils reads qty coils starting at 0-based addr (LSB first).
func (c *ModbusClient) ReadCoils(addr, qty uint16) ([]bool, error) {
	if qty == 0 || qty > MaxReadCoils {
		return nil, invalidFmt("读取线圈数量超限", "Modbus 协议单次读线圈上限为 2000", "1 到 2000")
	}
	pdu := make([]byte, 5)
	pdu[0] = FCReadCoils
	binary.BigEndian.PutUint16(pdu[1:3], addr)
	binary.BigEndian.PutUint16(pdu[3:5], qty)

	resp, err := c.transact(pdu)
	if err != nil {
		return nil, err
	}
	nBytes := (int(qty) + 7) / 8
	if int(resp[1]) != nBytes || len(resp) != 2+nBytes {
		return nil, commsIOFmt("读线圈响应字节数不符", "返回字节数与请求线圈数量不匹配", fmt.Sprintf("%d 字节", nBytes))
	}
	out := make([]bool, qty)
	for i := 0; i < int(qty); i++ {
		out[i] = (resp[2+i/8] & (1 << uint(i%8))) != 0
	}
	return out, nil
}

// WriteSingleCoil writes one coil at 0-based addr (true -> 0xFF00, false -> 0x0000).
func (c *ModbusClient) WriteSingleCoil(addr uint16, on bool) error {
	pdu := make([]byte, 5)
	pdu[0] = FCWriteSingleCoil
	binary.BigEndian.PutUint16(pdu[1:3], addr)
	if on {
		binary.BigEndian.PutUint16(pdu[3:5], 0xFF00)
	} else {
		binary.BigEndian.PutUint16(pdu[3:5], 0x0000)
	}
	_, err := c.transact(pdu)
	return err
}
