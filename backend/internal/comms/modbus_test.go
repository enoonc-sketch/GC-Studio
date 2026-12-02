package comms

import (
	"bytes"
	"errors"
	"net"
	"testing"
	"time"
)

// Reference Case 1: Fixed byte vectors for MBAP + PDU encoding/decoding.
func TestModbusFrameCodecFixedVectors(t *testing.T) {
	// 1. Read 40001..40002 (TID=0x0001, PID=0, Len=6, Unit=1, FC=03, Start=0, Qty=2)
	wantReadReq := []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x06, 0x01, 0x03, 0x00, 0x00, 0x00, 0x02}
	gotReadReq := EncodeMBAPFrame(MBAPFrame{
		TransactionID: 0x0001,
		ProtocolID:    0x0000,
		UnitID:        0x01,
		PDU:           []byte{0x03, 0x00, 0x00, 0x00, 0x02},
	})
	if !bytes.Equal(gotReadReq, wantReadReq) {
		t.Fatalf("read req bytes mismatch:\ngot =% X\nwant=% X", gotReadReq, wantReadReq)
	}

	// 2. Write single register 40001=35315 (0x89F3)
	wantWriteReq := []byte{0x00, 0x02, 0x00, 0x00, 0x00, 0x06, 0x01, 0x06, 0x00, 0x00, 0x89, 0xF3}
	gotWriteReq := EncodeMBAPFrame(MBAPFrame{
		TransactionID: 0x0002,
		ProtocolID:    0x0000,
		UnitID:        0x01,
		PDU:           []byte{0x06, 0x00, 0x00, 0x89, 0xF3},
	})
	if !bytes.Equal(gotWriteReq, wantWriteReq) {
		t.Fatalf("write req bytes mismatch:\ngot =% X\nwant=% X", gotWriteReq, wantWriteReq)
	}

	// 3. Exception response frame (FC=0x83, Exc=0x02)
	wantExc := []byte{0x00, 0x03, 0x00, 0x00, 0x00, 0x03, 0x01, 0x83, 0x02}
	gotExc := EncodeMBAPFrame(MBAPFrame{
		TransactionID: 0x0003,
		ProtocolID:    0x0000,
		UnitID:        0x01,
		PDU:           exceptionPDU(FCReadHoldingRegisters, ExcIllegalDataAddress),
	})
	if !bytes.Equal(gotExc, wantExc) {
		t.Fatalf("exception bytes mismatch:\ngot =% X\nwant=% X", gotExc, wantExc)
	}
}

// Reference Case 2: Slave exception codes, invalid MBAP disconnect, and TCP partial/sticky frame reassembly.
func TestModbusSlaveExceptionsAndPartialFrames(t *testing.T) {
	srv, err := NewModbusServer(353.15, 50000.0)
	if err != nil {
		t.Fatalf("NewModbusServer failed: %v", err)
	}
	defer srv.Stop()

	conn, err := net.DialTimeout("tcp", srv.Addr(), time.Second)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	// 1. Out-of-range read (start=8, qty=1) -> Exception 0x02
	reqOOB := EncodeMBAPFrame(MBAPFrame{TransactionID: 1, ProtocolID: 0, UnitID: 1, PDU: []byte{0x03, 0x00, 0x08, 0x00, 0x01}})
	if _, err := conn.Write(reqOOB); err != nil {
		t.Fatalf("write OOB failed: %v", err)
	}
	respOOB, err := ReadMBAPFrame(conn)
	if err != nil || !bytes.Equal(respOOB.PDU, []byte{0x83, 0x02}) {
		t.Fatalf("expected 83 02, got % X err=%v", respOOB.PDU, err)
	}

	// 2. Illegal function code 0x04 -> Exception 0x01
	reqFC := EncodeMBAPFrame(MBAPFrame{TransactionID: 2, ProtocolID: 0, UnitID: 1, PDU: []byte{0x04, 0x00, 0x00, 0x00, 0x01}})
	_, _ = conn.Write(reqFC)
	respFC, err := ReadMBAPFrame(conn)
	if err != nil || !bytes.Equal(respFC.PDU, []byte{0x84, 0x01}) {
		t.Fatalf("expected 84 01, got % X err=%v", respFC.PDU, err)
	}

	// 3. Coil write 0x1234 -> Exception 0x03
	reqCoil := EncodeMBAPFrame(MBAPFrame{TransactionID: 3, ProtocolID: 0, UnitID: 1, PDU: []byte{0x05, 0x00, 0x00, 0x12, 0x34}})
	_, _ = conn.Write(reqCoil)
	respCoil, err := ReadMBAPFrame(conn)
	if err != nil || !bytes.Equal(respCoil.PDU, []byte{0x85, 0x03}) {
		t.Fatalf("expected 85 03, got % X err=%v", respCoil.PDU, err)
	}

	// 3b. Quantity out-of-range / zero -> Exception 0x03
	reqZero := EncodeMBAPFrame(MBAPFrame{TransactionID: 30, ProtocolID: 0, UnitID: 1, PDU: []byte{0x03, 0x00, 0x00, 0x00, 0x00}})
	_, _ = conn.Write(reqZero)
	if respZero, err := ReadMBAPFrame(conn); err != nil || !bytes.Equal(respZero.PDU, []byte{0x83, 0x03}) {
		t.Fatalf("expected 83 03 for qty=0, got % X err=%v", respZero.PDU, err)
	}
	reqOverReg := EncodeMBAPFrame(MBAPFrame{TransactionID: 31, ProtocolID: 0, UnitID: 1, PDU: []byte{0x03, 0x00, 0x00, 0x00, 0x7E}}) // 126 > 125
	_, _ = conn.Write(reqOverReg)
	if respOverReg, err := ReadMBAPFrame(conn); err != nil || !bytes.Equal(respOverReg.PDU, []byte{0x83, 0x03}) {
		t.Fatalf("expected 83 03 for read qty=126, got % X err=%v", respOverReg.PDU, err)
	}
	reqOverCoil := EncodeMBAPFrame(MBAPFrame{TransactionID: 32, ProtocolID: 0, UnitID: 1, PDU: []byte{0x01, 0x00, 0x00, 0x07, 0xD1}}) // 2001 > 2000
	_, _ = conn.Write(reqOverCoil)
	if respOverCoil, err := ReadMBAPFrame(conn); err != nil || !bytes.Equal(respOverCoil.PDU, []byte{0x81, 0x03}) {
		t.Fatalf("expected 81 03 for coil qty=2001, got % X err=%v", respOverCoil.PDU, err)
	}

	// 3c. Sticky frames (two frames sent in a single Write) -> two valid responses
	fA := EncodeMBAPFrame(MBAPFrame{TransactionID: 33, ProtocolID: 0, UnitID: 1, PDU: []byte{0x03, 0x00, 0x06, 0x00, 0x01}})
	fB := EncodeMBAPFrame(MBAPFrame{TransactionID: 34, ProtocolID: 0, UnitID: 1, PDU: []byte{0x03, 0x00, 0x07, 0x00, 0x01}})
	_, _ = conn.Write(append(fA, fB...))
	if rA, err := ReadMBAPFrame(conn); err != nil || rA.TransactionID != 33 {
		t.Fatalf("sticky frame A failed: %+v err=%v", rA, err)
	}
	if rB, err := ReadMBAPFrame(conn); err != nil || rB.TransactionID != 34 {
		t.Fatalf("sticky frame B failed: %+v err=%v", rB, err)
	}

	// 3d. Probe connection with incomplete MBAP length (length=99, only 2 PDU bytes): close probe cleanly without poisoning shared conn
	probeConn, err := net.DialTimeout("tcp", srv.Addr(), time.Second)
	if err != nil {
		t.Fatalf("probe dial failed: %v", err)
	}
	badLen := []byte{0x00, 0x35, 0x00, 0x00, 0x00, 0x63, 0x01, 0x03, 0x00}
	_, _ = probeConn.Write(badLen)
	_ = probeConn.Close()

	// 4. Partial packet (split 12-byte read request into 5 + 7 bytes) -> valid response
	reqFull := EncodeMBAPFrame(MBAPFrame{TransactionID: 4, ProtocolID: 0, UnitID: 1, PDU: []byte{0x03, 0x00, 0x00, 0x00, 0x02}})
	_, _ = conn.Write(reqFull[:5])
	time.Sleep(20 * time.Millisecond)
	_, _ = conn.Write(reqFull[5:])
	respSplit, err := ReadMBAPFrame(conn)
	if err != nil || respSplit.TransactionID != 4 || respSplit.PDU[0] != 0x03 || respSplit.PDU[1] != 4 {
		t.Fatalf("partial frame failed: resp=%+v err=%v", respSplit, err)
	}

	// 5. Non-zero MBAP protocol ID -> server closes connection without reply
	badProto := []byte{0x00, 0x05, 0x00, 0x01, 0x00, 0x06, 0x01, 0x03, 0x00, 0x00, 0x00, 0x01}
	_, _ = conn.Write(badProto)
	_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, err := ReadMBAPFrame(conn); err == nil {
		t.Fatalf("expected connection close on non-zero protocol ID")
	}
}

func TestModbusClientServerRoundTripAndSessionIsolation(t *testing.T) {
	svc := NewService()

	// Create 4 isolated sessions; 5th must fail with ErrSessionLimit
	ids := make([]string, 0, MaxModbusSessions)
	for i := 0; i < MaxModbusSessions; i++ {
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

	// Write 40001 on session 0, verify session 1 is unaffected
	addr := RegOvenSetpoint
	wr, err := svc.WriteSession(ids[0], WriteRequest{Address: &addr, Values: []int64{40000}})
	if err != nil || !wr.Verified || wr.ReadBackValues[0] != 40000 {
		t.Fatalf("WriteSession failed: %+v err=%v", wr, err)
	}
	snap1, err := svc.GetSession(ids[1])
	if err != nil || snap1.Registers["40001"] == 40000 {
		t.Fatalf("session isolation broken: snap1=%+v err=%v", snap1, err)
	}

	// Start run -> RUNNING, sim time advances, second start -> ErrAlreadyRunning, then abort -> ABORTED
	started, err := svc.StartSession(ids[0])
	if err != nil || started.StateCode != SlaveStateRunning {
		t.Fatalf("StartSession failed: %+v err=%v", started, err)
	}
	if _, err := svc.StartSession(ids[0]); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("expected ErrAlreadyRunning, got %v", err)
	}
	time.Sleep(250 * time.Millisecond)
	mid, err := svc.GetSession(ids[0])
	if err != nil || mid.Registers["40008"] == 0 {
		t.Fatalf("expected sim time > 0 while running, got %+v err=%v", mid, err)
	}
	aborted, err := svc.AbortSession(ids[0])
	if err != nil || aborted.StateCode != SlaveStateAborted {
		t.Fatalf("AbortSession failed: %+v err=%v", aborted, err)
	}

	// Delete session -> subsequent GET returns ErrSessionNotFound
	if err := svc.DeleteSession(ids[0]); err != nil {
		t.Fatalf("DeleteSession failed: %v", err)
	}
	if _, err := svc.GetSession(ids[0]); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound after delete, got %v", err)
	}

	// Client read timeout after stopping slave -> 3-part Chinese error
	cliOnlySrv, err := NewModbusServer(353.15, 50000.0)
	if err != nil {
		t.Fatalf("NewModbusServer failed: %v", err)
	}
	cli, err := Dial(cliOnlySrv.Addr(), 150*time.Millisecond)
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}
	defer cli.Close()
	cliOnlySrv.Stop()
	if _, err := cli.ReadHoldingRegisters(0, 1); err == nil || !errors.Is(err, ErrCommsIO) {
		t.Fatalf("expected ErrCommsIO after slave stopped, got %v", err)
	}

	// State machine timing test: RUNNING (30.0 s) -> COOLING -> READY (5.0 s)
	tmSrv, err := NewModbusServer(353.15, 50000.0)
	if err != nil {
		t.Fatalf("NewModbusServer timing failed: %v", err)
	}
	defer tmSrv.Stop()
	tmSrv.mu.Lock()
	tmSrv.stateCode = SlaveStateRunning
	tmSrv.simTimeS = slaveRunDurationS - 0.15
	tmSrv.mu.Unlock()
	time.Sleep(250 * time.Millisecond)
	tmSrv.mu.Lock()
	stAfterRun := tmSrv.stateCode
	tmSrv.stateCode = SlaveStateCooling
	tmSrv.coolElapsedS = slaveCoolingDurationS - 0.15
	tmSrv.mu.Unlock()
	time.Sleep(250 * time.Millisecond)
	tmSrv.mu.Lock()
	stAfterCool := tmSrv.stateCode
	tmSrv.mu.Unlock()
	if stAfterRun != SlaveStateCooling || stAfterCool != SlaveStateReady {
		t.Fatalf("expected COOLING then READY transitions, got afterRun=%d afterCool=%d", stAfterRun, stAfterCool)
	}
}
