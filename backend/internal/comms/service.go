package comms

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

const (
	MaxModbusSessions        = 4
	DefaultSessionOvenK      = 353.15
	DefaultSessionPressPa    = 60000.0
	MaxSingleRegPressurePa   = 65535.0
	MaxSingleRegOvenCentisec = 65535.0
)

// CreateSessionRequest holds optional initial setpoints for a new Modbus lab session.
type CreateSessionRequest struct {
	OvenSetpointK     *float64 `json:"oven_setpoint_k,omitempty"`
	PressureSetpointP *float64 `json:"pressure_setpoint_pa,omitempty"`
}

// SessionSummary is returned on 201 Created.
type SessionSummary struct {
	ID    string `json:"id"`
	Port  int    `json:"port"`
	State string `json:"state"`
}

// SessionSnapshot is returned by GET /api/v1/comms/modbus/sessions/{id}.
type SessionSnapshot struct {
	ID        string            `json:"id"`
	Port      int               `json:"port"`
	StateCode uint16            `json:"state_code"`
	StateName string            `json:"state_name"`
	Registers map[string]uint16 `json:"registers"`
	Coils     map[string]bool   `json:"coils"`
	CreatedAt string            `json:"created_at"`
}

// WriteRequest writes either holding registers (address 40001..40008 + values) or a single coil (coil 1..4 + value).
type WriteRequest struct {
	Address *uint16 `json:"address,omitempty"`
	Values  []int64 `json:"values,omitempty"`
	Coil    *uint16 `json:"coil,omitempty"`
	Value   *bool   `json:"value,omitempty"`
}

// WriteResponse returns the read-back verified values.
type WriteResponse struct {
	Verified       bool     `json:"verified"`
	Address        *uint16  `json:"address,omitempty"`
	ReadBackValues []uint16 `json:"read_back_values,omitempty"`
	Coil           *uint16  `json:"coil,omitempty"`
	ReadBackCoil   *bool    `json:"read_back_coil,omitempty"`
}

type modbusSession struct {
	id        string
	server    *ModbusServer
	client    *ModbusClient
	createdAt string
}

// Service manages in-memory Modbus TCP lab sessions (max 4 concurrent, no DB persistence).
type Service struct {
	mu       sync.Mutex
	sessions map[string]*modbusSession
}

func NewService() *Service {
	return &Service{
		sessions: make(map[string]*modbusSession),
	}
}

func (s *Service) CreateSession(req CreateSessionRequest) (SessionSummary, error) {
	ovenK := DefaultSessionOvenK
	if req.OvenSetpointK != nil {
		v := *req.OvenSetpointK
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v*100.0 > MaxSingleRegOvenCentisec {
			return SessionSummary{}, invalidFmt(
				fmt.Sprintf("初始炉温设定值 oven_setpoint_k (%.2f K) 超出单寄存器刻度上限", v),
				"40001 寄存器以 0.01 K 存于 uint16（最大值 65535，对应 655.35 K）",
				"0 < oven_setpoint_k <= 655.35 K 的有限正数（默认 353.15 K）",
			)
		}
		ovenK = v
	}

	pressPa := DefaultSessionPressPa
	if req.PressureSetpointP != nil {
		v := *req.PressureSetpointP
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > MaxSingleRegPressurePa {
			return SessionSummary{}, invalidFmt(
				fmt.Sprintf("进口压力设定值 pressure_setpoint_pa (%.1f Pa) 超出寄存器表示范围", v),
				"40003 寄存器以 Pa 为单位存于 uint16，单寄存器最大可表示 65535 Pa（151987 Pa 超出单寄存器表示范围）",
				"0 < pressure_setpoint_pa <= 65535 Pa 的有限正数（默认 60000 Pa）",
			)
		}
		pressPa = v
	}

	s.mu.Lock()
	if len(s.sessions) >= MaxModbusSessions {
		s.mu.Unlock()
		return SessionSummary{}, fmt.Errorf("%w: 当前已有 %d 个活跃 Modbus 实验室会话：为控制本地端口与协程开销，最多允许 4 个并发会话；正确范围：先 DELETE 释放旧会话后再创建", ErrSessionLimit, MaxModbusSessions)
	}
	s.mu.Unlock()

	srv, err := NewModbusServer(ovenK, pressPa)
	if err != nil {
		return SessionSummary{}, err
	}
	cli, err := Dial(srv.Addr(), DefaultModbusTimeout)
	if err != nil {
		srv.Stop()
		return SessionSummary{}, err
	}

	id := generateSessionID()
	sess := &modbusSession{
		id:        id,
		server:    srv,
		client:    cli,
		createdAt: time.Now().UTC().Format(time.RFC3339Nano),
	}

	s.mu.Lock()
	if len(s.sessions) >= MaxModbusSessions {
		s.mu.Unlock()
		_ = cli.Close()
		srv.Stop()
		return SessionSummary{}, fmt.Errorf("%w: 当前已有 %d 个活跃 Modbus 实验室会话：最多允许 4 个并发会话；正确范围：先 DELETE 释放旧会话后再创建", ErrSessionLimit, MaxModbusSessions)
	}
	s.sessions[id] = sess
	s.mu.Unlock()

	return SessionSummary{
		ID:    id,
		Port:  srv.Port(),
		State: SlaveStateName(SlaveStateReady),
	}, nil
}

func (s *Service) getSession(id string) (*modbusSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[strings.TrimSpace(id)]
	if !ok {
		return nil, fmt.Errorf("%w: 通讯会话 %s 不存在或已关闭", ErrSessionNotFound, id)
	}
	return sess, nil
}

func (s *Service) GetSession(id string) (SessionSnapshot, error) {
	sess, err := s.getSession(id)
	if err != nil {
		return SessionSnapshot{}, err
	}
	regs, err := sess.client.ReadHoldingRegisters(0, RegCount)
	if err != nil {
		return SessionSnapshot{}, err
	}
	coils, err := sess.client.ReadCoils(0, CoilCount)
	if err != nil {
		return SessionSnapshot{}, err
	}
	return SessionSnapshot{
		ID:        sess.id,
		Port:      sess.server.Port(),
		StateCode: regs[6],
		StateName: SlaveStateName(regs[6]),
		Registers: map[string]uint16{
			"40001": regs[0],
			"40002": regs[1],
			"40003": regs[2],
			"40004": regs[3],
			"40005": regs[4],
			"40006": regs[5],
			"40007": regs[6],
			"40008": regs[7],
		},
		Coils: map[string]bool{
			"00001": coils[0],
			"00002": coils[1],
			"00003": coils[2],
			"00004": coils[3],
		},
		CreatedAt: sess.createdAt,
	}, nil
}

func (s *Service) WriteSession(id string, req WriteRequest) (WriteResponse, error) {
	sess, err := s.getSession(id)
	if err != nil {
		return WriteResponse{}, err
	}

	if req.Address != nil && req.Coil != nil {
		return WriteResponse{}, invalidFmt("不能同时指定寄存器 address 与线圈 coil", "单次写请求只支持一种 Modbus 对象类型", "仅传 {address, values} 或仅传 {coil, value}")
	}

	if req.Address != nil {
		addr := *req.Address
		if addr < RegOvenSetpoint || addr > RegSimTimeDeciS {
			return WriteResponse{}, invalidFmt(
				fmt.Sprintf("地址 %d 超出寄存器表 40001–40008", addr),
				"仿真从站仅映射 8 个保持寄存器",
				"40001–40008（其中可写地址为 40001、40003）",
			)
		}
		if len(req.Values) == 0 || len(req.Values) > MaxWriteRegisters {
			return WriteResponse{}, invalidFmt("写入寄存器 values 不能为空或超过 123 个", "缺少写入值或超出 Modbus 单次写上限", "长度 1 到 123 的单寄存器整数数组（0..65535）")
		}
		u16Vals := make([]uint16, len(req.Values))
		for i, v := range req.Values {
			if v < 0 || v > 65535 {
				return WriteResponse{}, invalidFmt(
					fmt.Sprintf("写入寄存器值 %d 超出单寄存器表示范围", v),
					"单个保持寄存器为 16 位无符号整数，单寄存器最大可表示 65535",
					"0 到 65535 的整数",
				)
			}
			u16Vals[i] = uint16(v)
		}
		offset := addr - RegOvenSetpoint
		if len(u16Vals) == 1 {
			if err := sess.client.WriteSingleRegister(offset, u16Vals[0]); err != nil {
				if errors.Is(err, ErrModbusException) {
					return WriteResponse{}, invalidFmt(err.Error(), "目标寄存器可能为只读或越界", "可写寄存器 40001 或 40003")
				}
				return WriteResponse{}, err
			}
		} else {
			if err := sess.client.WriteMultipleRegisters(offset, u16Vals); err != nil {
				if errors.Is(err, ErrModbusException) {
					return WriteResponse{}, invalidFmt(err.Error(), "多寄存器写入区间包含只读或越界地址", "仅写入可写寄存器地址")
				}
				return WriteResponse{}, err
			}
		}
		readBack, err := sess.client.ReadHoldingRegisters(offset, uint16(len(u16Vals)))
		if err != nil {
			return WriteResponse{}, err
		}
		for i := range u16Vals {
			if readBack[i] != u16Vals[i] {
				return WriteResponse{}, fmt.Errorf("%w: 寄存器 %d 写入 %d 但读回 %d", ErrWriteVerifyFailed, addr+uint16(i), u16Vals[i], readBack[i])
			}
		}
		return WriteResponse{
			Verified:       true,
			Address:        &addr,
			ReadBackValues: readBack,
		}, nil
	}

	if req.Coil != nil {
		if req.Value == nil {
			return WriteResponse{}, invalidFmt("写线圈缺少布尔字段 value", "无法确定写入 ON 还是 OFF", "true 或 false")
		}
		coil := *req.Coil
		if coil < CoilStartRun || coil > CoilSwitchValve {
			return WriteResponse{}, invalidFmt(
				fmt.Sprintf("线圈地址 %05d 超出线圈表 00001–00004", coil),
				"仿真从站仅映射 4 个线圈",
				"1 到 4（对应 00001–00004）",
			)
		}
		offset := coil - 1
		if err := sess.client.WriteSingleCoil(offset, *req.Value); err != nil {
			return WriteResponse{}, err
		}
		readBack, err := sess.client.ReadCoils(offset, 1)
		if err != nil {
			return WriteResponse{}, err
		}
		val := readBack[0]
		if coil >= CoilInjectValve && val != *req.Value {
			return WriteResponse{}, fmt.Errorf("%w: 线圈 %05d 写入 %v 但读回 %v", ErrWriteVerifyFailed, coil, *req.Value, val)
		}
		return WriteResponse{
			Verified:     true,
			Coil:         &coil,
			ReadBackCoil: &val,
		}, nil
	}

	return WriteResponse{}, invalidFmt("缺少写入目标 address 或 coil", "必须指定保持寄存器或线圈写入目标", "传 {address, values} 或 {coil, value}")
}

func (s *Service) StartSession(id string) (SessionSnapshot, error) {
	sess, err := s.getSession(id)
	if err != nil {
		return SessionSnapshot{}, err
	}
	regs, err := sess.client.ReadHoldingRegisters(6, 1)
	if err != nil {
		return SessionSnapshot{}, err
	}
	if regs[0] == SlaveStateRunning {
		return SessionSnapshot{}, fmt.Errorf("%w: 会话 %s 的仿真从站已在 RUNNING 状态：重复启动会打乱当前运行计时；正确范围：等待运行完成或先调用 /abort", ErrAlreadyRunning, id)
	}
	if err := sess.client.WriteSingleCoil(0, true); err != nil {
		return SessionSnapshot{}, err
	}
	return s.GetSession(id)
}

func (s *Service) AbortSession(id string) (SessionSnapshot, error) {
	sess, err := s.getSession(id)
	if err != nil {
		return SessionSnapshot{}, err
	}
	regs, err := sess.client.ReadHoldingRegisters(6, 1)
	if err != nil {
		return SessionSnapshot{}, err
	}
	// Idempotent abort: if already READY or ABORTED, return current snapshot without error.
	if regs[0] == SlaveStateReady || regs[0] == SlaveStateAborted {
		return s.GetSession(id)
	}
	if err := sess.client.WriteSingleCoil(1, true); err != nil {
		return SessionSnapshot{}, err
	}
	return s.GetSession(id)
}

func (s *Service) DeleteSession(id string) error {
	s.mu.Lock()
	sess, ok := s.sessions[strings.TrimSpace(id)]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("%w: 通讯会话 %s 不存在或已删除", ErrSessionNotFound, id)
	}
	delete(s.sessions, sess.id)
	s.mu.Unlock()

	_ = sess.client.Close()
	sess.server.Stop()
	return nil
}

func generateSessionID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("mb-%d", time.Now().UTC().UnixNano())
	}
	return "mb-" + hex.EncodeToString(b[:])
}
