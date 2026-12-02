package comms

import (
	"encoding/binary"
	"errors"
	"math"
	"net"
	"sync"
	"time"
)

const (
	defaultOvenSetpointK  = 353.15
	defaultPressSetpoint  = 60000.0 // uint16 Pa representation max 65535 Pa; 151987 Pa exceeds single uint16 register
	slaveTickInterval     = 100 * time.Millisecond
	slaveTickDtS          = 0.1
	slaveOvenLagTauS      = 10.0 // 1st-order demo lag, not calibrated to real hardware
	slavePressLagTauS     = 2.0  // 1st-order demo lag, not calibrated to real hardware
	slaveRunDurationS     = 30.0
	slaveCoolingDurationS = 5.0
)

// ModbusServer is a pure-Go localhost-only Modbus TCP slave simulator for the comms lab.
type ModbusServer struct {
	mu       sync.Mutex
	listener net.Listener
	port     int
	stopCh   chan struct{}
	stopOnce sync.Once
	wg       sync.WaitGroup

	// Continuous internal state for 1st-order lag (independent from P6 virtual instrument).
	ovenSetpointK  float64
	ovenActualK    float64
	pressSetpointP float64
	pressActualP   float64
	tcdTempK       float64
	fidTempK       float64
	stateCode      uint16
	simTimeS       float64
	coolElapsedS   float64

	// Coils 00001..00004 (0-indexed 0..3).
	coils [CoilCount]bool
}

// NewModbusServer starts a Modbus TCP slave bound strictly to 127.0.0.1:0.
func NewModbusServer(initOvenK, initPressPa float64) (*ModbusServer, error) {
	if initOvenK <= 0 {
		initOvenK = defaultOvenSetpointK
	}
	if initPressPa <= 0 {
		initPressPa = defaultPressSetpoint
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

	s := &ModbusServer{
		listener:       ln,
		port:           tcpAddr.Port,
		stopCh:         make(chan struct{}),
		ovenSetpointK:  initOvenK,
		ovenActualK:    initOvenK,
		pressSetpointP: initPressPa,
		pressActualP:   initPressPa,
		tcdTempK:       473.15,
		fidTempK:       523.15,
		stateCode:      SlaveStateReady,
	}

	s.wg.Add(2)
	go s.acceptLoop()
	go s.stateLoop()
	return s, nil
}

// Addr returns the localhost address "127.0.0.1:<port>".
func (s *ModbusServer) Addr() string {
	return s.listener.Addr().String()
}

// Port returns the ephemeral TCP port assigned by the OS.
func (s *ModbusServer) Port() int {
	return s.port
}

// Stop closes the listener and halts background goroutines.
func (s *ModbusServer) Stop() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
		_ = s.listener.Close()
	})
	s.wg.Wait()
}

func (s *ModbusServer) acceptLoop() {
	defer s.wg.Done()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			select {
			case <-s.stopCh:
				return
			default:
				return
			}
		}
		s.wg.Add(1)
		go s.handleConn(conn)
	}
}

func (s *ModbusServer) stateLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(slaveTickInterval)
	defer ticker.Stop()

	alphaOven := 1.0 - math.Exp(-slaveTickDtS/slaveOvenLagTauS)
	alphaPress := 1.0 - math.Exp(-slaveTickDtS/slavePressLagTauS)

	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.mu.Lock()
			s.ovenActualK += (s.ovenSetpointK - s.ovenActualK) * alphaOven
			s.pressActualP += (s.pressSetpointP - s.pressActualP) * alphaPress

			switch s.stateCode {
			case SlaveStateRunning:
				s.simTimeS += slaveTickDtS
				if s.simTimeS >= slaveRunDurationS {
					s.simTimeS = slaveRunDurationS
					s.stateCode = SlaveStateCooling
					s.coolElapsedS = 0
				}
			case SlaveStateCooling:
				s.coolElapsedS += slaveTickDtS
				if s.coolElapsedS >= slaveCoolingDurationS {
					s.stateCode = SlaveStateReady
					s.coils[0] = false
					s.coils[2] = false
				}
			}
			s.mu.Unlock()
		}
	}
}

func (s *ModbusServer) handleConn(conn net.Conn) {
	defer s.wg.Done()
	defer conn.Close()

	go func() {
		<-s.stopCh
		_ = conn.Close()
	}()

	for {
		req, err := ReadMBAPFrame(conn)
		if err != nil {
			return
		}
		respPDU := s.processPDU(req.PDU)
		respFrame := EncodeMBAPFrame(MBAPFrame{
			TransactionID: req.TransactionID,
			ProtocolID:    ModbusProtoID,
			UnitID:        req.UnitID,
			PDU:           respPDU,
		})
		if _, err := conn.Write(respFrame); err != nil {
			return
		}
	}
}

func exceptionPDU(fc, exc byte) []byte {
	return []byte{fc | 0x80, exc}
}

func clampUint16(v float64) uint16 {
	if v <= 0 {
		return 0
	}
	if v >= 65535.0 {
		return 65535
	}
	return uint16(math.Round(v))
}

func (s *ModbusServer) snapshotRegistersLocked() [RegCount]uint16 {
	return [RegCount]uint16{
		clampUint16(s.ovenSetpointK * 100.0),
		clampUint16(s.ovenActualK * 100.0),
		clampUint16(s.pressSetpointP),
		clampUint16(s.pressActualP),
		clampUint16(s.tcdTempK * 100.0),
		clampUint16(s.fidTempK * 100.0),
		s.stateCode,
		clampUint16(s.simTimeS * 10.0),
	}
}

func (s *ModbusServer) processPDU(pdu []byte) []byte {
	if len(pdu) < 1 {
		return exceptionPDU(0x00, ExcIllegalFunction)
	}
	fc := pdu[0]

	s.mu.Lock()
	defer s.mu.Unlock()

	switch fc {
	case FCReadHoldingRegisters:
		if len(pdu) != 5 {
			return exceptionPDU(fc, ExcIllegalDataValue)
		}
		start := binary.BigEndian.Uint16(pdu[1:3])
		qty := binary.BigEndian.Uint16(pdu[3:5])
		if qty == 0 || qty > MaxReadRegisters {
			return exceptionPDU(fc, ExcIllegalDataValue)
		}
		if int(start)+int(qty) > RegCount {
			return exceptionPDU(fc, ExcIllegalDataAddress)
		}
		regs := s.snapshotRegistersLocked()
		out := make([]byte, 2+int(qty)*2)
		out[0] = fc
		out[1] = byte(qty * 2)
		for i := 0; i < int(qty); i++ {
			binary.BigEndian.PutUint16(out[2+i*2:4+i*2], regs[int(start)+i])
		}
		return out

	case FCWriteSingleRegister:
		if len(pdu) != 5 {
			return exceptionPDU(fc, ExcIllegalDataValue)
		}
		addr := binary.BigEndian.Uint16(pdu[1:3])
		val := binary.BigEndian.Uint16(pdu[3:5])
		if !s.writeRegisterLocked(addr, val) {
			return exceptionPDU(fc, ExcIllegalDataAddress)
		}
		out := make([]byte, 5)
		copy(out, pdu)
		return out

	case FCWriteMultipleRegisters:
		if len(pdu) < 6 {
			return exceptionPDU(fc, ExcIllegalDataValue)
		}
		start := binary.BigEndian.Uint16(pdu[1:3])
		qty := binary.BigEndian.Uint16(pdu[3:5])
		byteCount := int(pdu[5])
		if qty == 0 || qty > MaxWriteRegisters || byteCount != int(qty)*2 || len(pdu) != 6+byteCount {
			return exceptionPDU(fc, ExcIllegalDataValue)
		}
		// Validate all target addresses are writable before mutating.
		for i := 0; i < int(qty); i++ {
			a := uint16(int(start) + i)
			if a != 0 && a != 2 {
				return exceptionPDU(fc, ExcIllegalDataAddress)
			}
		}
		for i := 0; i < int(qty); i++ {
			val := binary.BigEndian.Uint16(pdu[6+i*2 : 8+i*2])
			s.writeRegisterLocked(uint16(int(start)+i), val)
		}
		out := make([]byte, 5)
		out[0] = fc
		binary.BigEndian.PutUint16(out[1:3], start)
		binary.BigEndian.PutUint16(out[3:5], qty)
		return out

	case FCReadCoils:
		if len(pdu) != 5 {
			return exceptionPDU(fc, ExcIllegalDataValue)
		}
		start := binary.BigEndian.Uint16(pdu[1:3])
		qty := binary.BigEndian.Uint16(pdu[3:5])
		if qty == 0 || qty > MaxReadCoils {
			return exceptionPDU(fc, ExcIllegalDataValue)
		}
		if int(start)+int(qty) > CoilCount {
			return exceptionPDU(fc, ExcIllegalDataAddress)
		}
		nBytes := (int(qty) + 7) / 8
		out := make([]byte, 2+nBytes)
		out[0] = fc
		out[1] = byte(nBytes)
		for i := 0; i < int(qty); i++ {
			if s.coils[int(start)+i] {
				out[2+i/8] |= 1 << uint(i%8)
			}
		}
		return out

	case FCWriteSingleCoil:
		if len(pdu) != 5 {
			return exceptionPDU(fc, ExcIllegalDataValue)
		}
		addr := binary.BigEndian.Uint16(pdu[1:3])
		rawVal := binary.BigEndian.Uint16(pdu[3:5])
		if rawVal != 0x0000 && rawVal != 0xFF00 {
			return exceptionPDU(fc, ExcIllegalDataValue)
		}
		if int(addr) >= CoilCount {
			return exceptionPDU(fc, ExcIllegalDataAddress)
		}
		on := rawVal == 0xFF00
		s.writeCoilLocked(addr, on)
		out := make([]byte, 5)
		copy(out, pdu)
		return out

	default:
		return exceptionPDU(fc, ExcIllegalFunction)
	}
}

func (s *ModbusServer) writeRegisterLocked(offset, val uint16) bool {
	switch offset {
	case 0: // 40001 oven setpoint (0.01 K)
		s.ovenSetpointK = float64(val) / 100.0
		return true
	case 2: // 40003 pressure setpoint (Pa)
		s.pressSetpointP = float64(val)
		return true
	default:
		return false
	}
}

func (s *ModbusServer) writeCoilLocked(offset uint16, on bool) {
	switch offset {
	case 0: // 00001 start run (write 1 -> IDLE/READY -> RUNNING; write 0 no-op)
		if on && (s.stateCode == SlaveStateIdle || s.stateCode == SlaveStateReady || s.stateCode == SlaveStateAborted) {
			s.stateCode = SlaveStateRunning
			s.simTimeS = 0
			s.coils[0] = true
			s.coils[1] = false
		}
	case 1: // 00002 abort run (write 1 -> ABORTED; write 0 no-op)
		if on {
			if s.stateCode == SlaveStateRunning || s.stateCode == SlaveStateCooling {
				s.stateCode = SlaveStateAborted
			}
			s.coils[0] = false
			s.coils[1] = true
			s.coils[2] = false
			s.coils[3] = false
		}
	case 2: // 00003 injection valve
		s.coils[2] = on
	case 3: // 00004 switching valve
		s.coils[3] = on
	}
}
