package opcua

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"net"
	"sync"
	"time"
)

const (
	defaultOvenSetpointK     = 353.15
	defaultPressureSetpointP = 60000.0
	defaultSessionTimeout    = 60 * time.Second
	serverTickInterval       = 100 * time.Millisecond
	serverTickDtS            = 0.1
	serverOvenLagTauS        = 10.0 // 1st-order demo lag, not calibrated to real hardware
	serverPressLagTauS       = 2.0  // 1st-order demo lag, not calibrated to real hardware
	serverRunDurationS       = 30.0
	serverCoolingDurationS   = 5.0
)

type monitoredItem struct {
	itemID        uint32
	clientHandle  uint32
	nodeID        string
	lastSent      Variant
	hasSent       bool
	pending       *DataChangeItem
	overflowCount uint32
}

type subscriptionState struct {
	id                uint32
	sessionID         uint32
	publishIntervalMs float64
	lifetimeCount     uint32
	maxKeepAlive      uint32
	keepAliveCounter  uint32
	items             map[uint32]*monitoredItem
}

type sessionState struct {
	id         uint32
	authToken  uint32
	activated  bool
	timeout    time.Duration
	lastActive time.Time
}

// Server is a minimal pure-Go localhost-only OPC UA binary server for the comms lab.
type Server struct {
	mu             sync.Mutex
	listener       net.Listener
	port           int
	sessionTimeout time.Duration
	stopCh         chan struct{}
	stopOnce       sync.Once
	wg             sync.WaitGroup

	nextChannelID uint32
	nextTokenID   uint32
	nextSessionID uint32
	nextSubID     uint32
	nextItemID    uint32

	sessions      map[uint32]*sessionState
	subscriptions map[uint32]*subscriptionState

	// Independent lab simulation state (does not drive P6 or touch P6 DB).
	ovenSetpointK  float64
	ovenActualK    float64
	pressSetpointP float64
	pressActualP   float64
	tcdActualK     float64
	fidActualK     float64
	runState       uint32
	simTimeS       float64
	coolElapsedS   float64
}

// NewServer starts a minimal OPC UA server bound strictly to 127.0.0.1:0.
func NewServer(initOvenK, initPressPa float64, sessionTimeout time.Duration) (*Server, error) {
	if initOvenK <= 0 {
		initOvenK = defaultOvenSetpointK
	}
	if initPressPa <= 0 {
		initPressPa = defaultPressureSetpointP
	}
	if sessionTimeout <= 0 {
		sessionTimeout = defaultSessionTimeout
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		_ = ln.Close()
		return nil, errors.New("failed to resolve local TCP port")
	}

	s := &Server{
		listener:       ln,
		port:           tcpAddr.Port,
		sessionTimeout: sessionTimeout,
		stopCh:         make(chan struct{}),
		sessions:       make(map[uint32]*sessionState),
		subscriptions:  make(map[uint32]*subscriptionState),
		ovenSetpointK:  initOvenK,
		ovenActualK:    initOvenK,
		pressSetpointP: initPressPa,
		pressActualP:   initPressPa,
		tcdActualK:     473.15,
		fidActualK:     523.15,
		runState:       RunStateReady,
	}

	s.wg.Add(2)
	go s.acceptLoop()
	go s.stateLoop()
	return s, nil
}

func (s *Server) Addr() string {
	return s.listener.Addr().String()
}

func (s *Server) Port() int {
	return s.port
}

func (s *Server) EndpointURL() string {
	return fmt.Sprintf("opc.tcp://127.0.0.1:%d", s.port)
}

func (s *Server) Stop() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
		_ = s.listener.Close()
	})
	s.wg.Wait()
}

func (s *Server) acceptLoop() {
	defer s.wg.Done()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.wg.Add(1)
		go s.handleConn(conn)
	}
}

func (s *Server) stateLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(serverTickInterval)
	defer ticker.Stop()

	alphaOven := 1.0 - math.Exp(-serverTickDtS/serverOvenLagTauS)
	alphaPress := 1.0 - math.Exp(-serverTickDtS/serverPressLagTauS)

	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			now := time.Now().UTC()
			s.mu.Lock()
			s.ovenActualK += (s.ovenSetpointK - s.ovenActualK) * alphaOven
			s.pressActualP += (s.pressSetpointP - s.pressActualP) * alphaPress

			switch s.runState {
			case RunStateRunning:
				s.simTimeS += serverTickDtS
				if s.simTimeS >= serverRunDurationS {
					s.simTimeS = serverRunDurationS
					s.runState = RunStateCooling
					s.coolElapsedS = 0
				}
			case RunStateCooling:
				s.coolElapsedS += serverTickDtS
				if s.coolElapsedS >= serverCoolingDurationS {
					s.runState = RunStateReady
				}
			}

			// Expire inactive sessions and their bound subscriptions.
			for sid, sess := range s.sessions {
				if now.Sub(sess.lastActive) > sess.timeout {
					delete(s.sessions, sid)
					s.deleteSessionSubscriptionsLocked(sid)
				}
			}

			// Sample monitored items (queue size 1: drop oldest, increment overflowCount).
			s.sampleMonitoredItemsLocked(now)
			s.mu.Unlock()
		}
	}
}

func (s *Server) deleteSessionSubscriptionsLocked(sessionID uint32) {
	for subID, sub := range s.subscriptions {
		if sub.sessionID == sessionID {
			delete(s.subscriptions, subID)
		}
	}
}

func (s *Server) sampleMonitoredItemsLocked(now time.Time) {
	ts := DateTimeFromTime(now)
	for _, sub := range s.subscriptions {
		for _, item := range sub.items {
			cur, code := s.readNodeLocked(item.nodeID)
			if code != StatusGood {
				continue
			}
			if !item.hasSent || !variantsEqual(item.lastSent, cur) {
				if item.pending != nil {
					item.overflowCount++
				}
				item.pending = &DataChangeItem{
					ClientHandle:    item.clientHandle,
					NodeID:          item.nodeID,
					Value:           cur,
					SourceTimestamp: ts,
					ServerTimestamp: ts,
					OverflowCount:   item.overflowCount,
				}
				item.lastSent = cur
				item.hasSent = true
			}
		}
	}
}

func variantsEqual(a, b Variant) bool {
	if a.Type != b.Type {
		return false
	}
	switch a.Type {
	case TypeDouble:
		return a.Double == b.Double
	case TypeUInt32:
		return a.UInt32 == b.UInt32
	case TypeInt32:
		return a.Int32 == b.Int32
	case TypeBoolean:
		return a.BoolVal == b.BoolVal
	case TypeString:
		return a.StrNull == b.StrNull && a.StrVal == b.StrVal
	default:
		return false
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer s.wg.Done()
	defer conn.Close()

	go func() {
		<-s.stopCh
		_ = conn.Close()
	}()

	var connChannelID uint32

	for {
		msgType, payload, err := ReadMessage(conn)
		if err != nil {
			return
		}

		switch msgType {
		case MsgTypeHello:
			if _, err := DecodeHello(payload); err != nil {
				_, _ = conn.Write(EncodeError(StatusBadInvalidArgument, "invalid HEL payload"))
				return
			}
			if _, err := conn.Write(EncodeAck(0, 65536, 65536, MaxMessageBytes, 16)); err != nil {
				return
			}

		case MsgTypeOpen:
			resp, chanID, ok := s.handleOpenSecureChannel(payload, connChannelID)
			if _, err := conn.Write(resp); err != nil {
				return
			}
			if !ok {
				return
			}
			connChannelID = chanID

		case MsgTypeMsg:
			resp := s.handleServiceMessage(payload, connChannelID)
			if _, err := conn.Write(resp); err != nil {
				return
			}

		default:
			_, _ = conn.Write(EncodeError(StatusBadServiceUnsupported, "unsupported message type"))
			return
		}
	}
}

func (s *Server) handleOpenSecureChannel(payload []byte, existingChanID uint32) ([]byte, uint32, bool) {
	r := bytes.NewReader(payload)
	reqHandle, err := readUint32(r)
	if err != nil {
		return EncodeError(StatusBadInvalidArgument, "malformed OPN"), 0, false
	}
	policy, _, err := readString(r)
	if err != nil {
		return EncodeError(StatusBadInvalidArgument, "malformed security policy"), 0, false
	}
	secMode, err := readUint32(r)
	if err != nil {
		return EncodeError(StatusBadInvalidArgument, "malformed security mode"), 0, false
	}

	if policy != SecurityPolicyNone || secMode != SecurityModeNone {
		return EncodeError(StatusBadSecurityPolicyRejected, "only SecurityPolicy#None and MessageSecurityMode=None are supported"), 0, false
	}

	s.mu.Lock()
	chanID := existingChanID
	if chanID == 0 {
		s.nextChannelID++
		chanID = s.nextChannelID
	}
	s.nextTokenID++
	tokenID := s.nextTokenID
	s.mu.Unlock()

	var out bytes.Buffer
	writeUint32(&out, SvcOpenSecureChannelResp)
	writeResponseHeader(&out, ResponseHeader{
		Timestamp:     DateTimeFromTime(time.Now().UTC()),
		RequestHandle: reqHandle,
		ServiceResult: StatusGood,
	})
	writeUint32(&out, chanID)
	writeUint32(&out, tokenID)
	writeUint32(&out, 3600000) // revised lifetime ms
	return EncodeFrame(MsgTypeOpen, ChunkFinal, out.Bytes()), chanID, true
}

func (s *Server) handleServiceMessage(payload []byte, connChannelID uint32) []byte {
	r := bytes.NewReader(payload)
	chanID, err := readUint32(r)
	if err != nil || chanID == 0 || chanID != connChannelID {
		return EncodeError(StatusBadSecurityPolicyRejected, "invalid secure channel id")
	}
	svcID, err := readUint32(r)
	if err != nil {
		return EncodeError(StatusBadInvalidArgument, "missing service id")
	}
	reqHdr, err := readRequestHeader(r)
	if err != nil {
		return EncodeError(StatusBadInvalidArgument, "malformed request header")
	}

	var body bytes.Buffer
	writeUint32(&body, chanID)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	nowDT := DateTimeFromTime(now)

	// Session lifecycle services
	switch svcID {
	case SvcCreateSessionReq:
		reqTimeoutMs, _ := readFloat64(r)
		timeout := s.sessionTimeout
		if reqTimeoutMs > 0 && time.Duration(reqTimeoutMs)*time.Millisecond < timeout {
			timeout = time.Duration(reqTimeoutMs) * time.Millisecond
		}
		s.nextSessionID++
		sid := s.nextSessionID
		tok := sid + 10000
		s.sessions[sid] = &sessionState{
			id:         sid,
			authToken:  tok,
			activated:  false,
			timeout:    timeout,
			lastActive: now,
		}
		writeUint32(&body, SvcCreateSessionResp)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusGood})
		writeUint32(&body, sid)
		writeUint32(&body, tok)
		writeFloat64(&body, float64(timeout.Milliseconds()))
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())

	case SvcActivateSessionReq:
		sess := s.findSessionByTokenLocked(reqHdr.AuthToken)
		if sess == nil {
			writeUint32(&body, SvcActivateSessionResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadSessionIdInvalid})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		identityType, err := readUint32(r)
		if err != nil || identityType != IdentityAnonymous {
			writeUint32(&body, SvcActivateSessionResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadIdentityTokenInvalid})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		sess.activated = true
		sess.lastActive = now
		writeUint32(&body, SvcActivateSessionResp)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusGood})
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())

	case SvcCloseSessionReq:
		sess := s.findSessionByTokenLocked(reqHdr.AuthToken)
		if sess == nil {
			writeUint32(&body, SvcCloseSessionResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadSessionIdInvalid})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		delete(s.sessions, sess.id)
		s.deleteSessionSubscriptionsLocked(sess.id)
		writeUint32(&body, SvcCloseSessionResp)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusGood})
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
	}

	// All remaining services require a valid activated session.
	sess := s.findSessionByTokenLocked(reqHdr.AuthToken)
	if sess == nil || !sess.activated {
		writeUint32(&body, svcID+3)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadSessionIdInvalid})
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
	}
	sess.lastActive = now

	switch svcID {
	case SvcReadReq:
		nodeID, _, err := readString(r)
		attrID, err2 := readUint32(r)
		if err != nil || err2 != nil {
			writeUint32(&body, SvcReadResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadInvalidArgument})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		if attrID != AttrValue {
			writeUint32(&body, SvcReadResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadAttributeIdInvalid})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		val, code := s.readNodeLocked(nodeID)
		writeUint32(&body, SvcReadResp)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: code})
		if code == StatusGood {
			_ = EncodeVariant(&body, val)
		}
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())

	case SvcWriteReq:
		nodeID, _, err := readString(r)
		attrID, err2 := readUint32(r)
		val, err3 := DecodeVariant(r)
		if err != nil || err2 != nil || err3 != nil {
			writeUint32(&body, SvcWriteResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadInvalidArgument})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		if attrID != AttrValue {
			writeUint32(&body, SvcWriteResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadAttributeIdInvalid})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		code := s.writeNodeLocked(nodeID, val)
		if code == StatusGood {
			s.sampleMonitoredItemsLocked(now)
		}
		writeUint32(&body, SvcWriteResp)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: code})
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())

	case SvcBrowseReq:
		nodeID, _, err := readString(r)
		refTypeID, err2 := readUint32(r)
		if err != nil || err2 != nil {
			writeUint32(&body, SvcBrowseResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadInvalidArgument})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		if nodeID != NodeGCStudio {
			writeUint32(&body, SvcBrowseResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadNodeIdUnknown})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		var refs []BrowseResult
		if refTypeID == 0 || refTypeID == RefTypeHierarchical {
			refs = gcStudioNodes()
		}
		writeUint32(&body, SvcBrowseResp)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusGood})
		writeUint32(&body, uint32(len(refs)))
		for _, ref := range refs {
			writeString(&body, ref.NodeID)
			writeString(&body, ref.BrowseName)
			writeUint32(&body, ref.NodeClass)
		}
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())

	case SvcCallReq:
		methodID, _, err := readString(r)
		argCount, err2 := readUint32(r)
		if err != nil || err2 != nil {
			writeUint32(&body, SvcCallResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadInvalidArgument})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		code := s.callMethodLocked(methodID, argCount)
		if code == StatusGood {
			s.sampleMonitoredItemsLocked(now)
		}
		writeUint32(&body, SvcCallResp)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: code})
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())

	case SvcCreateSubscriptionReq:
		reqPubMs, err1 := readFloat64(r)
		lifetime, err2 := readUint32(r)
		keepAlive, err3 := readUint32(r)
		if err1 != nil || err2 != nil || err3 != nil {
			writeUint32(&body, SvcCreateSubscriptionResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadInvalidArgument})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		if reqPubMs < 100.0 {
			reqPubMs = 100.0
		}
		if keepAlive == 0 {
			keepAlive = 10
		}
		if lifetime == 0 {
			lifetime = 100
		}
		s.nextSubID++
		subID := s.nextSubID
		s.subscriptions[subID] = &subscriptionState{
			id:                subID,
			sessionID:         sess.id,
			publishIntervalMs: reqPubMs,
			lifetimeCount:     lifetime,
			maxKeepAlive:      keepAlive,
			items:             make(map[uint32]*monitoredItem),
		}
		writeUint32(&body, SvcCreateSubscriptionResp)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusGood})
		writeUint32(&body, subID)
		writeFloat64(&body, reqPubMs)
		writeUint32(&body, lifetime)
		writeUint32(&body, keepAlive)
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())

	case SvcCreateMonitoredItemsReq:
		subID, err1 := readUint32(r)
		nodeID, _, err2 := readString(r)
		mode, err3 := readUint32(r)
		samplingMs, err4 := readFloat64(r)
		clientHandle, err5 := readUint32(r)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil {
			writeUint32(&body, SvcCreateMonitoredItemsRsp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadInvalidArgument})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		sub, ok := s.subscriptions[subID]
		if !ok || sub.sessionID != sess.id {
			writeUint32(&body, SvcCreateMonitoredItemsRsp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadInvalidArgument})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		if mode != MonitoringReporting {
			writeUint32(&body, SvcCreateMonitoredItemsRsp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadInvalidArgument})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		curVal, code := s.readNodeLocked(nodeID)
		if code != StatusGood {
			writeUint32(&body, SvcCreateMonitoredItemsRsp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: code})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		if samplingMs < 100.0 {
			samplingMs = 100.0
		}
		s.nextItemID++
		itemID := s.nextItemID
		sub.items[itemID] = &monitoredItem{
			itemID:       itemID,
			clientHandle: clientHandle,
			nodeID:       nodeID,
			lastSent:     curVal,
			hasSent:      true,
		}
		writeUint32(&body, SvcCreateMonitoredItemsRsp)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusGood})
		writeUint32(&body, itemID)
		writeFloat64(&body, samplingMs)
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())

	case SvcPublishReq:
		subID, err := readUint32(r)
		if err != nil {
			writeUint32(&body, SvcPublishResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadInvalidArgument})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		sub, ok := s.subscriptions[subID]
		if !ok || sub.sessionID != sess.id {
			writeUint32(&body, SvcPublishResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadInvalidArgument})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		var changes []DataChangeItem
		for _, item := range sub.items {
			if item.pending != nil {
				changes = append(changes, *item.pending)
				item.pending = nil
				item.overflowCount = 0
			}
		}
		if len(changes) == 0 {
			sub.keepAliveCounter++
		} else {
			sub.keepAliveCounter = 0
		}
		writeUint32(&body, SvcPublishResp)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusGood})
		writeUint32(&body, subID)
		writeUint32(&body, uint32(len(changes)))
		for _, ch := range changes {
			writeUint32(&body, ch.ClientHandle)
			writeString(&body, ch.NodeID)
			_ = EncodeVariant(&body, ch.Value)
			writeInt64(&body, ch.SourceTimestamp)
			writeInt64(&body, ch.ServerTimestamp)
			writeUint32(&body, ch.OverflowCount)
		}
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())

	case SvcDeleteSubscriptionsReq:
		subID, err := readUint32(r)
		if err != nil {
			writeUint32(&body, SvcDeleteSubscriptionsResp)
			writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadInvalidArgument})
			return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
		}
		if sub, ok := s.subscriptions[subID]; ok && sub.sessionID == sess.id {
			delete(s.subscriptions, subID)
		}
		writeUint32(&body, SvcDeleteSubscriptionsResp)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusGood})
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())

	default:
		writeUint32(&body, svcID+3)
		writeResponseHeader(&body, ResponseHeader{Timestamp: nowDT, RequestHandle: reqHdr.RequestHandle, ServiceResult: StatusBadServiceUnsupported})
		return EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes())
	}
}

func (s *Server) findSessionByTokenLocked(token uint32) *sessionState {
	for _, sess := range s.sessions {
		if sess.authToken == token {
			return sess
		}
	}
	return nil
}

func (s *Server) readNodeLocked(nodeID string) (Variant, uint32) {
	switch nodeID {
	case NodeOvenSetpoint:
		return DoubleVariant(s.ovenSetpointK), StatusGood
	case NodeOvenActual:
		return DoubleVariant(s.ovenActualK), StatusGood
	case NodePressureSetpoint:
		return DoubleVariant(s.pressSetpointP), StatusGood
	case NodePressureActual:
		return DoubleVariant(s.pressActualP), StatusGood
	case NodeTcdActual:
		return DoubleVariant(s.tcdActualK), StatusGood
	case NodeFidActual:
		return DoubleVariant(s.fidActualK), StatusGood
	case NodeRunState:
		return UInt32Variant(s.runState), StatusGood
	case NodeSimulatedTime:
		return DoubleVariant(s.simTimeS), StatusGood
	default:
		return Variant{}, StatusBadNodeIdUnknown
	}
}

func (s *Server) writeNodeLocked(nodeID string, val Variant) uint32 {
	switch nodeID {
	case NodeOvenSetpoint:
		if val.Type != TypeDouble {
			return StatusBadTypeMismatch
		}
		if math.IsNaN(val.Double) || math.IsInf(val.Double, 0) || val.Double <= 0 || val.Double > 600.0 {
			return StatusBadOutOfRange
		}
		s.ovenSetpointK = val.Double
		return StatusGood
	case NodePressureSetpoint:
		if val.Type != TypeDouble {
			return StatusBadTypeMismatch
		}
		if math.IsNaN(val.Double) || math.IsInf(val.Double, 0) || val.Double <= 0 || val.Double > 65535.0 {
			return StatusBadOutOfRange
		}
		s.pressSetpointP = val.Double
		return StatusGood
	case NodeOvenActual, NodePressureActual, NodeTcdActual, NodeFidActual, NodeRunState, NodeSimulatedTime:
		return StatusBadNotWritable
	default:
		return StatusBadNodeIdUnknown
	}
}

func (s *Server) callMethodLocked(methodID string, argCount uint32) uint32 {
	if argCount != 0 {
		return StatusBadInvalidArgument
	}
	switch methodID {
	case NodeStartRun:
		if s.runState == RunStateRunning || s.runState == RunStateCooling {
			return StatusBadInvalidArgument
		}
		s.runState = RunStateRunning
		s.simTimeS = 0
		return StatusGood
	case NodeAbortRun:
		if s.runState == RunStateRunning || s.runState == RunStateCooling {
			s.runState = RunStateAborted
		}
		return StatusGood
	default:
		return StatusBadNodeIdUnknown
	}
}

func gcStudioNodes() []BrowseResult {
	return []BrowseResult{
		{NodeID: NodeOvenSetpoint, BrowseName: "OvenSetpoint", NodeClass: NodeClassVariable},
		{NodeID: NodeOvenActual, BrowseName: "OvenActual", NodeClass: NodeClassVariable},
		{NodeID: NodePressureSetpoint, BrowseName: "PressureSetpoint", NodeClass: NodeClassVariable},
		{NodeID: NodePressureActual, BrowseName: "PressureActual", NodeClass: NodeClassVariable},
		{NodeID: NodeTcdActual, BrowseName: "TcdActual", NodeClass: NodeClassVariable},
		{NodeID: NodeFidActual, BrowseName: "FidActual", NodeClass: NodeClassVariable},
		{NodeID: NodeRunState, BrowseName: "RunState", NodeClass: NodeClassVariable},
		{NodeID: NodeSimulatedTime, BrowseName: "SimulatedTime", NodeClass: NodeClassVariable},
		{NodeID: NodeStartRun, BrowseName: "StartRun", NodeClass: NodeClassMethod},
		{NodeID: NodeAbortRun, BrowseName: "AbortRun", NodeClass: NodeClassMethod},
	}
}
