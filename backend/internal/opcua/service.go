package opcua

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

const MaxOPCUASessions = 4

// CreateSessionRequest holds optional initial setpoints for a new OPC UA lab session.
type CreateSessionRequest struct {
	OvenSetpointK     *float64 `json:"oven_setpoint_k,omitempty"`
	PressureSetpointP *float64 `json:"pressure_setpoint_pa,omitempty"`
}

// SessionSummary is returned on 201 Created.
type SessionSummary struct {
	ID          string `json:"id"`
	EndpointURL string `json:"endpoint_url"`
	State       string `json:"state"`
}

// SessionSnapshot is returned by GET /api/v1/comms/opcua/sessions/{id}.
type SessionSnapshot struct {
	ID            string         `json:"id"`
	EndpointURL   string         `json:"endpoint_url"`
	StateCode     uint32         `json:"state_code"`
	StateName     string         `json:"state_name"`
	SimulatedTime float64        `json:"simulated_time_s"`
	Nodes         map[string]any `json:"nodes"`
	CreatedAt     string         `json:"created_at"`
}

// WriteRequest writes a single variable node by NodeId.
type WriteRequest struct {
	NodeID string `json:"node_id"`
	Value  any    `json:"value"`
}

// WriteResponse returns the read-back verified value.
type WriteResponse struct {
	Verified      bool   `json:"verified"`
	NodeID        string `json:"node_id"`
	ReadBackValue any    `json:"read_back_value"`
}

type opcuaSession struct {
	id        string
	server    *Server
	client    *Client
	createdAt string
}

// Service manages in-memory OPC UA lab sessions (max 4 concurrent, no DB persistence).
type Service struct {
	mu       sync.Mutex
	sessions map[string]*opcuaSession
}

func NewService() *Service {
	return &Service{
		sessions: make(map[string]*opcuaSession),
	}
}

func (s *Service) CreateSession(req CreateSessionRequest) (SessionSummary, error) {
	ovenK := defaultOvenSetpointK
	if req.OvenSetpointK != nil {
		v := *req.OvenSetpointK
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 600.0 {
			return SessionSummary{}, invalidFmt(
				fmt.Sprintf("初始炉温设定值 oven_setpoint_k (%.2f K) 超出有效范围", v),
				"实验室炉温设定值须为正数且不超过 600 K 上限",
				"0 < oven_setpoint_k <= 600 K（默认 353.15 K）",
			)
		}
		ovenK = v
	}
	pressPa := defaultPressureSetpointP
	if req.PressureSetpointP != nil {
		v := *req.PressureSetpointP
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 65535.0 {
			return SessionSummary{}, invalidFmt(
				fmt.Sprintf("初始压力设定值 pressure_setpoint_pa (%.1f Pa) 超出有效范围", v),
				"为与 Modbus 实验室保持一致，压力设定值上限为 65535 Pa",
				"0 < pressure_setpoint_pa <= 65535 Pa（默认 60000 Pa）",
			)
		}
		pressPa = v
	}

	s.mu.Lock()
	if len(s.sessions) >= MaxOPCUASessions {
		s.mu.Unlock()
		return SessionSummary{}, fmt.Errorf("%w: 当前已有 %d 个活跃 OPC UA 实验室会话：最多允许 4 个并发会话；正确范围：先 DELETE 释放旧会话后再创建", ErrSessionLimit, MaxOPCUASessions)
	}
	s.mu.Unlock()

	srv, err := NewServer(ovenK, pressPa, defaultSessionTimeout)
	if err != nil {
		return SessionSummary{}, err
	}
	cli, err := Dial(srv.Addr(), DefaultOPCUATimeout)
	if err != nil {
		srv.Stop()
		return SessionSummary{}, err
	}

	id := generateSessionID()
	sess := &opcuaSession{
		id:        id,
		server:    srv,
		client:    cli,
		createdAt: time.Now().UTC().Format(time.RFC3339Nano),
	}

	s.mu.Lock()
	if len(s.sessions) >= MaxOPCUASessions {
		s.mu.Unlock()
		_ = cli.Close()
		srv.Stop()
		return SessionSummary{}, fmt.Errorf("%w: 当前已有 %d 个活跃 OPC UA 实验室会话：最多允许 4 个并发会话；正确范围：先 DELETE 释放旧会话后再创建", ErrSessionLimit, MaxOPCUASessions)
	}
	s.sessions[id] = sess
	s.mu.Unlock()

	return SessionSummary{
		ID:          id,
		EndpointURL: srv.EndpointURL(),
		State:       RunStateName(RunStateReady),
	}, nil
}

func (s *Service) getSession(id string) (*opcuaSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[strings.TrimSpace(id)]
	if !ok {
		return nil, fmt.Errorf("%w: OPC UA 通讯会话 %s 不存在或已关闭", ErrSessionNotFound, id)
	}
	return sess, nil
}

func (s *Service) GetSession(id string) (SessionSnapshot, error) {
	sess, err := s.getSession(id)
	if err != nil {
		return SessionSnapshot{}, err
	}

	nodeList := []string{
		NodeOvenSetpoint,
		NodeOvenActual,
		NodePressureSetpoint,
		NodePressureActual,
		NodeTcdActual,
		NodeFidActual,
		NodeRunState,
		NodeSimulatedTime,
	}
	nodes := make(map[string]any, len(nodeList))
	var stateCode uint32
	var simTime float64

	for _, nid := range nodeList {
		v, err := sess.client.Read(nid)
		if err != nil {
			return SessionSnapshot{}, err
		}
		switch v.Type {
		case TypeDouble:
			nodes[nid] = v.Double
			if nid == NodeSimulatedTime {
				simTime = v.Double
			}
		case TypeUInt32:
			nodes[nid] = v.UInt32
			if nid == NodeRunState {
				stateCode = v.UInt32
			}
		case TypeInt32:
			nodes[nid] = v.Int32
		case TypeBoolean:
			nodes[nid] = v.BoolVal
		case TypeString:
			nodes[nid] = v.StrVal
		}
	}

	return SessionSnapshot{
		ID:            sess.id,
		EndpointURL:   sess.server.EndpointURL(),
		StateCode:     stateCode,
		StateName:     RunStateName(stateCode),
		SimulatedTime: simTime,
		Nodes:         nodes,
		CreatedAt:     sess.createdAt,
	}, nil
}

func (s *Service) WriteSession(id string, req WriteRequest) (WriteResponse, error) {
	sess, err := s.getSession(id)
	if err != nil {
		return WriteResponse{}, err
	}
	nid := strings.TrimSpace(req.NodeID)
	if nid == "" {
		return WriteResponse{}, invalidFmt("节点 node_id 不能为空", "缺少写入目标节点标识", "ns=2;s=OvenSetpoint 或 ns=2;s=PressureSetpoint")
	}

	var v Variant
	switch val := req.Value.(type) {
	case float64:
		v = DoubleVariant(val)
	case bool:
		v = BoolVariant(val)
	case string:
		v = StringVariant(val)
	default:
		return WriteResponse{}, invalidFmt("写入值 value 类型不支持", "仅支持 JSON 数值、布尔或字符串类型", "Double 节点请传有限数值")
	}

	if err := sess.client.Write(nid, v); err != nil {
		if errors.Is(err, ErrOPCUAStatus) {
			return WriteResponse{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		return WriteResponse{}, err
	}

	rb, err := sess.client.Read(nid)
	if err != nil {
		return WriteResponse{}, err
	}
	if !variantsEqual(v, rb) {
		return WriteResponse{}, fmt.Errorf("%w: 节点 %s 写入与读回值不一致", ErrWriteVerifyFailed, nid)
	}
	var rbAny any
	switch rb.Type {
	case TypeDouble:
		rbAny = rb.Double
	case TypeUInt32:
		rbAny = rb.UInt32
	case TypeInt32:
		rbAny = rb.Int32
	case TypeBoolean:
		rbAny = rb.BoolVal
	case TypeString:
		rbAny = rb.StrVal
	}
	return WriteResponse{
		Verified:      true,
		NodeID:        nid,
		ReadBackValue: rbAny,
	}, nil
}

func (s *Service) StartSession(id string) (SessionSnapshot, error) {
	sess, err := s.getSession(id)
	if err != nil {
		return SessionSnapshot{}, err
	}
	st, err := sess.client.Read(NodeRunState)
	if err != nil {
		return SessionSnapshot{}, err
	}
	if st.UInt32 == RunStateRunning || st.UInt32 == RunStateCooling {
		return SessionSnapshot{}, fmt.Errorf("%w: 会话 %s 的 OPC UA 服务器当前处于 %s，无法重复启动；正确范围：等待回到 READY 或先调用 /abort", ErrAlreadyRunning, id, RunStateName(st.UInt32))
	}
	if err := sess.client.Call(NodeStartRun); err != nil {
		if errors.Is(err, ErrOPCUAStatus) {
			return SessionSnapshot{}, fmt.Errorf("%w: %v", ErrAlreadyRunning, err)
		}
		return SessionSnapshot{}, err
	}
	return s.GetSession(id)
}

func (s *Service) AbortSession(id string) (SessionSnapshot, error) {
	sess, err := s.getSession(id)
	if err != nil {
		return SessionSnapshot{}, err
	}
	if err := sess.client.Call(NodeAbortRun); err != nil {
		return SessionSnapshot{}, err
	}
	return s.GetSession(id)
}

func (s *Service) DeleteSession(id string) error {
	s.mu.Lock()
	sess, ok := s.sessions[strings.TrimSpace(id)]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("%w: OPC UA 通讯会话 %s 不存在或已删除", ErrSessionNotFound, id)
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
		return fmt.Sprintf("ua-%d", time.Now().UTC().UnixNano())
	}
	return "ua-" + hex.EncodeToString(b[:])
}
