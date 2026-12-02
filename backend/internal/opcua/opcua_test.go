package opcua

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

// Reference Case 1: Fixed byte vectors for HEL, ERR, Variant (Double/UInt32/Int32/Boolean/String), and Chunked C+F frames.
func TestOPCUAFrameAndVariantFixedVectors(t *testing.T) {
	// 1. HEL frame fixed vector (32 bytes, little-endian)
	wantHEL := []byte{
		0x48, 0x45, 0x4C, 0x46, 0x20, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00,
		0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x10, 0x00,
		0x10, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	}
	gotHEL := EncodeHello(HelloMessage{
		ProtocolVersion: 0,
		ReceiveBufSize:  65536,
		SendBufSize:     65536,
		MaxMessageSize:  1048576,
		MaxChunkCount:   16,
		EndpointURL:     "",
	})
	if !bytes.Equal(gotHEL, wantHEL) {
		t.Fatalf("HEL bytes mismatch:\ngot =% X\nwant=% X", gotHEL, wantHEL)
	}

	// 2. ERR frame with BadSecurityPolicyRejected (0x80150000)
	wantERR := []byte{
		0x45, 0x52, 0x52, 0x46, 0x10, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x15, 0x80, 0x00, 0x00, 0x00, 0x00,
	}
	gotERR := EncodeError(StatusBadSecurityPolicyRejected, "")
	if !bytes.Equal(gotERR, wantERR) {
		t.Fatalf("ERR bytes mismatch:\ngot =% X\nwant=% X", gotERR, wantERR)
	}

	// 3. Variant fixed vectors
	// Double 353.15 -> TypeDouble(0x0B) + LE IEEE 754
	var bD bytes.Buffer
	_ = EncodeVariant(&bD, DoubleVariant(353.15))
	wantD := []byte{0x0B, 0x66, 0x66, 0x66, 0x66, 0x66, 0x12, 0x76, 0x40}
	if !bytes.Equal(bD.Bytes(), wantD) {
		t.Fatalf("Double 353.15 mismatch: got=% X want=% X", bD.Bytes(), wantD)
	}
	decD, err := DecodeVariant(bytes.NewReader(wantD))
	if err != nil || decD.Type != TypeDouble || decD.Double != 353.15 {
		t.Fatalf("Double decode failed: %+v err=%v", decD, err)
	}

	// Double 360.0
	var bD2 bytes.Buffer
	_ = EncodeVariant(&bD2, DoubleVariant(360.0))
	wantD2 := []byte{0x0B, 0x00, 0x00, 0x00, 0x00, 0x00, 0x80, 0x76, 0x40}
	if !bytes.Equal(bD2.Bytes(), wantD2) {
		t.Fatalf("Double 360.0 mismatch: got=% X want=% X", bD2.Bytes(), wantD2)
	}

	// UInt32 2, Int32 -5, Boolean true, String "" & "炉温"
	for _, tc := range []struct {
		name string
		v    Variant
		want []byte
	}{
		{"uint32", UInt32Variant(2), []byte{0x07, 0x02, 0x00, 0x00, 0x00}},
		{"int32", Int32Variant(-5), []byte{0x06, 0xFB, 0xFF, 0xFF, 0xFF}},
		{"bool", BoolVariant(true), []byte{0x01, 0x01}},
		{"empty_str", StringVariant(""), []byte{0x0C, 0x00, 0x00, 0x00, 0x00}},
		{"cn_str", StringVariant("炉温"), []byte{0x0C, 0x06, 0x00, 0x00, 0x00, 0xE7, 0x82, 0x89, 0xE6, 0xB8, 0xA9}},
	} {
		var buf bytes.Buffer
		if err := EncodeVariant(&buf, tc.v); err != nil {
			t.Fatalf("[%s] encode failed: %v", tc.name, err)
		}
		if !bytes.Equal(buf.Bytes(), tc.want) {
			t.Fatalf("[%s] bytes mismatch: got=% X want=% X", tc.name, buf.Bytes(), tc.want)
		}
		dec, err := DecodeVariant(bytes.NewReader(tc.want))
		if err != nil || !variantsEqual(dec, tc.v) {
			t.Fatalf("[%s] decode mismatch: got=%+v want=%+v err=%v", tc.name, dec, tc.v, err)
		}
	}

	// Invalid Variant type code -> decode error
	if _, err := DecodeVariant(bytes.NewReader([]byte{0xFF})); err == nil {
		t.Fatalf("expected error for invalid variant type code 0xFF")
	}

	// 4. Chunked C + F reassembly
	c1 := EncodeFrame(MsgTypeMsg, ChunkIntermediate, []byte{0x01, 0x02, 0x03})
	c2 := EncodeFrame(MsgTypeMsg, ChunkFinal, []byte{0x04, 0x05})
	mt, reassembled, err := ReadMessage(bytes.NewReader(append(c1, c2...)))
	if err != nil || mt != MsgTypeMsg || !bytes.Equal(reassembled, []byte{0x01, 0x02, 0x03, 0x04, 0x05}) {
		t.Fatalf("chunk reassembly failed: mt=%s data=% X err=%v", mt, reassembled, err)
	}
}

// Reference Case 2: Server protocol error codes, chunked requests, and >1 MiB disconnect over real localhost TCP.
func TestOPCUAServerErrorsAndFraming(t *testing.T) {
	srv, err := NewServer(353.15, 60000.0, 60*time.Second)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	defer srv.Stop()

	cli, err := Dial(srv.Addr(), time.Second)
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}
	defer cli.Close()

	assertStatus := func(name string, err error, wantCode uint32) {
		t.Helper()
		var se *StatusError
		if !errors.As(err, &se) || se.Code != wantCode {
			t.Fatalf("[%s] expected status 0x%08X, got %v", name, wantCode, err)
		}
	}

	// Unknown NodeId -> BadNodeIdUnknown
	_, err = cli.Read("ns=2;s=NoSuchNode")
	assertStatus("unknown_node", err, StatusBadNodeIdUnknown)

	// Write read-only variable -> BadNotWritable
	err = cli.Write(NodeOvenActual, DoubleVariant(360.0))
	assertStatus("read_only", err, StatusBadNotWritable)

	// Type mismatch -> BadTypeMismatch
	err = cli.Write(NodeOvenSetpoint, UInt32Variant(360))
	assertStatus("type_mismatch", err, StatusBadTypeMismatch)

	// Out of range (700 K > 600 K) -> BadOutOfRange
	err = cli.Write(NodeOvenSetpoint, DoubleVariant(700.0))
	assertStatus("out_of_range", err, StatusBadOutOfRange)

	// Rejected security policy -> BadSecurityPolicyRejected
	rawConn, err := net.DialTimeout("tcp", srv.Addr(), time.Second)
	if err != nil {
		t.Fatalf("raw dial failed: %v", err)
	}
	defer rawConn.Close()
	_, _ = rawConn.Write(EncodeHello(HelloMessage{ReceiveBufSize: 65536, SendBufSize: 65536, MaxMessageSize: MaxMessageBytes, MaxChunkCount: 16}))
	_, _, _ = ReadMessage(rawConn)
	var badOPN bytes.Buffer
	writeUint32(&badOPN, 1)
	writeString(&badOPN, "http://opcfoundation.org/UA/SecurityPolicy#Basic256Sha256")
	writeUint32(&badOPN, 3)
	_, _ = rawConn.Write(EncodeFrame(MsgTypeOpen, ChunkFinal, badOPN.Bytes()))
	mt, body, err := ReadMessage(rawConn)
	if err != nil || mt != MsgTypeError {
		t.Fatalf("expected ERR for rejected policy, got mt=%s err=%v", mt, err)
	}
	if code, _, _ := DecodeError(body); code != StatusBadSecurityPolicyRejected {
		t.Fatalf("expected 0x80150000, got 0x%08X", code)
	}

	// Oversized frame (> 1 MiB) -> server disconnects
	bigConn, err := net.DialTimeout("tcp", srv.Addr(), time.Second)
	if err != nil {
		t.Fatalf("big dial failed: %v", err)
	}
	defer bigConn.Close()
	var bigHdr [8]byte
	copy(bigHdr[0:3], MsgTypeHello)
	bigHdr[3] = ChunkFinal
	binary.LittleEndian.PutUint32(bigHdr[4:8], MaxFrameBytes+100)
	_, _ = bigConn.Write(bigHdr[:])
	_ = bigConn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, _, err := ReadMessage(bigConn); err == nil {
		t.Fatalf("expected disconnect on oversized frame")
	}
}

func TestOPCUAClientRoundTripSubscribeAndTiming(t *testing.T) {
	srv, err := NewServer(353.15, 60000.0, 60*time.Second)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	defer srv.Stop()

	cli, err := Dial(srv.Addr(), 2*time.Second)
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}
	defer cli.Close()

	// 1. Browse GCStudio returns 10 child nodes
	refs, err := cli.Browse(NodeGCStudio)
	if err != nil || len(refs) != 10 {
		t.Fatalf("expected 10 nodes under GCStudio, got %d err=%v", len(refs), err)
	}

	// 2. Subscribe to OvenSetpoint and verify DataChangeNotification within 1 s
	var mu sync.Mutex
	var gotVal float64
	gotCh := make(chan struct{}, 1)
	sub, err := cli.Subscribe([]string{NodeOvenSetpoint}, func(nodeID string, value Variant) {
		if nodeID == NodeOvenSetpoint && value.Type == TypeDouble {
			mu.Lock()
			gotVal = value.Double
			mu.Unlock()
			select {
			case gotCh <- struct{}{}:
			default:
			}
		}
	})
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}
	if err := cli.Write(NodeOvenSetpoint, DoubleVariant(375.5)); err != nil {
		t.Fatalf("Write OvenSetpoint failed: %v", err)
	}
	select {
	case <-gotCh:
	case <-time.After(1 * time.Second):
		t.Fatalf("did not receive DataChangeNotification within 1 s")
	}
	mu.Lock()
	if gotVal != 375.5 {
		t.Fatalf("expected notification value 375.5, got %v", gotVal)
	}
	mu.Unlock()
	_ = sub.Close()

	// 3. Call StartRun -> RUNNING + sim time advances -> AbortRun -> ABORTED
	if err := cli.Call(NodeStartRun); err != nil {
		t.Fatalf("Call StartRun failed: %v", err)
	}
	time.Sleep(250 * time.Millisecond)
	st, err := cli.Read(NodeRunState)
	if err != nil || st.UInt32 != RunStateRunning {
		t.Fatalf("expected RUNNING, got %+v err=%v", st, err)
	}
	simT, err := cli.Read(NodeSimulatedTime)
	if err != nil || simT.Double <= 0 {
		t.Fatalf("expected SimulatedTime > 0, got %+v err=%v", simT, err)
	}
	if err := cli.Call(NodeAbortRun); err != nil {
		t.Fatalf("Call AbortRun failed: %v", err)
	}
	st2, err := cli.Read(NodeRunState)
	if err != nil || st2.UInt32 != RunStateAborted {
		t.Fatalf("expected ABORTED, got %+v err=%v", st2, err)
	}

	// 4. State machine timing: RUNNING (30.0 s) -> COOLING -> READY (5.0 s)
	srv.mu.Lock()
	srv.runState = RunStateRunning
	srv.simTimeS = serverRunDurationS - 0.15
	srv.mu.Unlock()
	time.Sleep(250 * time.Millisecond)
	srv.mu.Lock()
	stAfterRun := srv.runState
	srv.runState = RunStateCooling
	srv.coolElapsedS = serverCoolingDurationS - 0.15
	srv.mu.Unlock()
	time.Sleep(250 * time.Millisecond)
	srv.mu.Lock()
	stAfterCool := srv.runState
	srv.mu.Unlock()
	if stAfterRun != RunStateCooling || stAfterCool != RunStateReady {
		t.Fatalf("expected COOLING then READY, got afterRun=%d afterCool=%d", stAfterRun, stAfterCool)
	}

	// 5. Timeout / IO error after server stops
	srv.Stop()
	if _, err := cli.Read(NodeOvenActual); err == nil || !errors.Is(err, ErrCommsIO) {
		t.Fatalf("expected ErrCommsIO after server stopped, got %v", err)
	}
}

func TestOPCUASessionIsolationAndLimit(t *testing.T) {
	svc := NewService()
	ids := make([]string, 0, MaxOPCUASessions)
	for i := 0; i < MaxOPCUASessions; i++ {
		sum, err := svc.CreateSession(CreateSessionRequest{})
		if err != nil {
			t.Fatalf("CreateSession #%d failed: %v", i+1, err)
		}
		ids = append(ids, sum.ID)
	}
	defer func() {
		for _, id := range ids {
			_ = svc.DeleteSession(id)
		}
	}()

	if _, err := svc.CreateSession(CreateSessionRequest{}); !errors.Is(err, ErrSessionLimit) {
		t.Fatalf("expected ErrSessionLimit on 5th session, got %v", err)
	}

	// Write session 0, verify session 1 is isolated
	if _, err := svc.WriteSession(ids[0], WriteRequest{NodeID: NodeOvenSetpoint, Value: 400.0}); err != nil {
		t.Fatalf("WriteSession failed: %v", err)
	}
	snap1, err := svc.GetSession(ids[1])
	if err != nil || snap1.Nodes[NodeOvenSetpoint] == 400.0 {
		t.Fatalf("session isolation broken: snap1=%+v err=%v", snap1, err)
	}
}
