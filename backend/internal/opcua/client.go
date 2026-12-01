package opcua

import (
	"bytes"
	"fmt"
	"net"
	"sync"
	"time"
)

const DefaultOPCUATimeout = 2 * time.Second

// Client is a pure-Go serialized OPC UA binary client without auto-reconnect.
type Client struct {
	mu        sync.Mutex
	conn      net.Conn
	timeout   time.Duration
	channelID uint32
	sessionID uint32
	authToken uint32
	reqHandle uint32
}

// ClientSubscription manages a background Publish polling loop for a single OPC UA subscription.
type ClientSubscription struct {
	client   *Client
	subID    uint32
	stopCh   chan struct{}
	stopOnce sync.Once
	doneCh   chan struct{}
}

// Close stops the background Publish loop and deletes the subscription on the server.
func (cs *ClientSubscription) Close() error {
	cs.stopOnce.Do(func() {
		close(cs.stopCh)
	})
	<-cs.doneCh
	return cs.client.deleteSubscription(cs.subID)
}

// Dial performs TCP connect + HEL/ACK + OpenSecureChannel(None) + CreateSession + ActivateSession(Anonymous).
func Dial(addr string, timeout time.Duration) (*Client, error) {
	if timeout <= 0 {
		timeout = DefaultOPCUATimeout
	}
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, commsIOFmt(
			fmt.Sprintf("连接 OPC UA 服务器 %s 失败", addr),
			fmt.Sprintf("底层 TCP 建连错误（%v）", err),
			"确认本地仿真 OPC UA 服务器已启动且端口可达",
		)
	}

	c := &Client{
		conn:    conn,
		timeout: timeout,
	}

	if err := c.handshake(addr); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil
	}
	if c.authToken != 0 && c.channelID != 0 {
		var body bytes.Buffer
		c.reqHandle++
		writeUint32(&body, c.channelID)
		writeUint32(&body, SvcCloseSessionReq)
		writeRequestHeader(&body, RequestHeader{
			AuthToken:     c.authToken,
			Timestamp:     DateTimeFromTime(time.Now().UTC()),
			RequestHandle: c.reqHandle,
		})
		_ = c.conn.SetDeadline(time.Now().Add(200 * time.Millisecond))
		_, _ = c.conn.Write(EncodeFrame(MsgTypeMsg, ChunkFinal, body.Bytes()))
		_, _, _ = ReadMessage(c.conn)
	}
	err := c.conn.Close()
	c.conn = nil
	return err
}

func (c *Client) handshake(addr string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// 1. HEL / ACK
	_ = c.conn.SetDeadline(time.Now().Add(c.timeout))
	hel := EncodeHello(HelloMessage{
		ProtocolVersion: 0,
		ReceiveBufSize:  65536,
		SendBufSize:     65536,
		MaxMessageSize:  MaxMessageBytes,
		MaxChunkCount:   16,
		EndpointURL:     "opc.tcp://" + addr,
	})
	if _, err := c.conn.Write(hel); err != nil {
		return commsIOFmt("发送 OPC UA HEL 握手帧失败", err.Error(), "检查本地连接")
	}
	mt, payload, err := ReadMessage(c.conn)
	if err != nil {
		return commsIOFmt("读取 OPC UA ACK 握手响应失败", err.Error(), "检查服务端状态")
	}
	if mt == MsgTypeError {
		code, _, _ := DecodeError(payload)
		return StatusMessage(code)
	}
	if mt != MsgTypeAck {
		return commsIOFmt(fmt.Sprintf("握手响应类型异常（期望 ACK，收到 %s）", mt), "协议握手未通过", "标准 OPC UA ACK")
	}

	// 2. OpenSecureChannel (None)
	c.reqHandle++
	opnHandle := c.reqHandle
	var opnBuf bytes.Buffer
	writeUint32(&opnBuf, opnHandle)
	writeString(&opnBuf, SecurityPolicyNone)
	writeUint32(&opnBuf, SecurityModeNone)
	_ = c.conn.SetDeadline(time.Now().Add(c.timeout))
	if _, err := c.conn.Write(EncodeFrame(MsgTypeOpen, ChunkFinal, opnBuf.Bytes())); err != nil {
		return commsIOFmt("发送 OpenSecureChannel 失败", err.Error(), "检查本地连接")
	}
	mt, payload, err = ReadMessage(c.conn)
	if err != nil {
		return commsIOFmt("读取 OpenSecureChannel 响应失败", err.Error(), "检查服务端状态")
	}
	if mt == MsgTypeError {
		code, _, _ := DecodeError(payload)
		return StatusMessage(code)
	}
	r := bytes.NewReader(payload)
	svcID, err := readUint32(r)
	if err != nil || svcID != SvcOpenSecureChannelResp {
		return commsIOFmt("OpenSecureChannel 响应服务 ID 异常", "未能建立安全通道", "SvcOpenSecureChannelResp(449)")
	}
	respHdr, err := readResponseHeader(r)
	if err != nil {
		return commsIOFmt("OpenSecureChannel 响应头解析失败", err.Error(), "完整二进制响应头")
	}
	if respHdr.ServiceResult != StatusGood {
		return StatusMessage(respHdr.ServiceResult)
	}
	if respHdr.RequestHandle != opnHandle {
		return commsIOFmt("OpenSecureChannel RequestHandle 回显不匹配", "请求响应错位", "一致的 RequestHandle")
	}
	chanID, err := readUint32(r)
	if err != nil || chanID == 0 {
		return commsIOFmt("服务端未分配有效 SecureChannelId", "安全通道初始化失败", "> 0 的通道编号")
	}
	c.channelID = chanID

	// 3. CreateSession
	var csPayload bytes.Buffer
	writeFloat64(&csPayload, float64(defaultSessionTimeout.Milliseconds()))
	respReader, err := c.callServiceLocked(SvcCreateSessionReq, SvcCreateSessionResp, csPayload.Bytes())
	if err != nil {
		return err
	}
	sid, err1 := readUint32(respReader)
	tok, err2 := readUint32(respReader)
	if err1 != nil || err2 != nil {
		return commsIOFmt("CreateSession 响应字段缺失", "无法获取 SessionId/AuthToken", "完整 CreateSessionResponse")
	}
	c.sessionID = sid
	c.authToken = tok

	// 4. ActivateSession (Anonymous)
	var actPayload bytes.Buffer
	writeUint32(&actPayload, IdentityAnonymous)
	if _, err := c.callServiceLocked(SvcActivateSessionReq, SvcActivateSessionResp, actPayload.Bytes()); err != nil {
		return err
	}
	return nil
}

func (c *Client) callServiceLocked(reqSvcID, wantRespSvcID uint32, svcBody []byte) (*bytes.Reader, error) {
	if c.conn == nil {
		return nil, commsIOFmt("OPC UA 连接已关闭", "客户端不做自动重连，连接关闭后无法继续收发", "重新建连或创建新会话")
	}

	c.reqHandle++
	handle := c.reqHandle

	var frameBody bytes.Buffer
	writeUint32(&frameBody, c.channelID)
	writeUint32(&frameBody, reqSvcID)
	writeRequestHeader(&frameBody, RequestHeader{
		AuthToken:     c.authToken,
		Timestamp:     DateTimeFromTime(time.Now().UTC()),
		RequestHandle: handle,
	})
	frameBody.Write(svcBody)

	_ = c.conn.SetDeadline(time.Now().Add(c.timeout))
	if _, err := c.conn.Write(EncodeFrame(MsgTypeMsg, ChunkFinal, frameBody.Bytes())); err != nil {
		return nil, commsIOFmt("发送 OPC UA 服务请求失败", fmt.Sprintf("连接中断或写超时（%v）", err), "检查服务端运行状态")
	}

	mt, payload, err := ReadMessage(c.conn)
	if err != nil {
		return nil, commsIOFmt("读取 OPC UA 服务响应失败", fmt.Sprintf("连接中断或读超时（%v）", err), "检查服务端运行状态与超时配置")
	}
	if mt == MsgTypeError {
		code, _, _ := DecodeError(payload)
		return nil, StatusMessage(code)
	}
	if mt != MsgTypeMsg {
		return nil, commsIOFmt(fmt.Sprintf("响应消息类型异常（期望 MSG，收到 %s）", mt), "协议状态不一致", "MSG")
	}

	r := bytes.NewReader(payload)
	chanID, err := readUint32(r)
	if err != nil || chanID != c.channelID {
		return nil, commsIOFmt("响应 SecureChannelId 不匹配", "通道标识错位", "与当前连接一致的 SecureChannelId")
	}
	respSvcID, err := readUint32(r)
	if err != nil {
		return nil, commsIOFmt("响应缺少 ServiceId", err.Error(), "合法服务响应")
	}
	respHdr, err := readResponseHeader(r)
	if err != nil {
		return nil, commsIOFmt("响应头解码失败", err.Error(), "合法 ResponseHeader")
	}
	if respHdr.RequestHandle != handle {
		return nil, commsIOFmt(fmt.Sprintf("RequestHandle 回显不匹配（期望 %d，收到 %d）", handle, respHdr.RequestHandle), "请求与响应错位", "一致的 RequestHandle")
	}
	if respHdr.ServiceResult != StatusGood {
		return nil, StatusMessage(respHdr.ServiceResult)
	}
	if respSvcID != wantRespSvcID {
		return nil, commsIOFmt(fmt.Sprintf("响应服务 ID 不匹配（期望 %d，收到 %d）", wantRespSvcID, respSvcID), "对端返回了非预期服务响应", fmt.Sprintf("ServiceId=%d", wantRespSvcID))
	}
	return r, nil
}

func (c *Client) Read(nodeID string) (Variant, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	var body bytes.Buffer
	writeString(&body, nodeID)
	writeUint32(&body, AttrValue)

	r, err := c.callServiceLocked(SvcReadReq, SvcReadResp, body.Bytes())
	if err != nil {
		return Variant{}, err
	}
	return DecodeVariant(r)
}

func (c *Client) Write(nodeID string, val Variant) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	var body bytes.Buffer
	writeString(&body, nodeID)
	writeUint32(&body, AttrValue)
	if err := EncodeVariant(&body, val); err != nil {
		return invalidFmt(err.Error(), "不支持的 Variant 类型", "Double/UInt32/Int32/Boolean/String")
	}

	_, err := c.callServiceLocked(SvcWriteReq, SvcWriteResp, body.Bytes())
	return err
}

func (c *Client) Browse(nodeID string) ([]BrowseResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	var body bytes.Buffer
	writeString(&body, nodeID)
	writeUint32(&body, RefTypeHierarchical)

	r, err := c.callServiceLocked(SvcBrowseReq, SvcBrowseResp, body.Bytes())
	if err != nil {
		return nil, err
	}
	count, err := readUint32(r)
	if err != nil {
		return nil, err
	}
	out := make([]BrowseResult, 0, count)
	for i := uint32(0); i < count; i++ {
		nid, _, err1 := readString(r)
		bname, _, err2 := readString(r)
		nc, err3 := readUint32(r)
		if err1 != nil || err2 != nil || err3 != nil {
			return nil, commsIOFmt("Browse 响应节点项解码失败", "响应数据不完整", "完整 BrowseResult 列表")
		}
		out = append(out, BrowseResult{NodeID: nid, BrowseName: bname, NodeClass: nc})
	}
	return out, nil
}

func (c *Client) Call(methodID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	var body bytes.Buffer
	writeString(&body, methodID)
	writeUint32(&body, 0) // no input arguments

	_, err := c.callServiceLocked(SvcCallReq, SvcCallResp, body.Bytes())
	return err
}

func (c *Client) Subscribe(nodeIDs []string, onChange func(nodeID string, value Variant)) (*ClientSubscription, error) {
	c.mu.Lock()
	var subBody bytes.Buffer
	writeFloat64(&subBody, 100.0)
	writeUint32(&subBody, 100)
	writeUint32(&subBody, 10)
	r, err := c.callServiceLocked(SvcCreateSubscriptionReq, SvcCreateSubscriptionResp, subBody.Bytes())
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	subID, err := readUint32(r)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}

	for idx, nid := range nodeIDs {
		var miBody bytes.Buffer
		writeUint32(&miBody, subID)
		writeString(&miBody, nid)
		writeUint32(&miBody, MonitoringReporting)
		writeFloat64(&miBody, 100.0)
		writeUint32(&miBody, uint32(idx+1))
		if _, err := c.callServiceLocked(SvcCreateMonitoredItemsReq, SvcCreateMonitoredItemsRsp, miBody.Bytes()); err != nil {
			c.mu.Unlock()
			_ = c.deleteSubscription(subID)
			return nil, err
		}
	}
	c.mu.Unlock()

	cs := &ClientSubscription{
		client: c,
		subID:  subID,
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}

	go func() {
		defer close(cs.doneCh)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-cs.stopCh:
				return
			case <-ticker.C:
				changes, err := c.publish(subID)
				if err != nil {
					continue
				}
				if onChange != nil {
					for _, ch := range changes {
						onChange(ch.NodeID, ch.Value)
					}
				}
			}
		}
	}()

	return cs, nil
}

func (c *Client) publish(subID uint32) ([]DataChangeItem, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	var body bytes.Buffer
	writeUint32(&body, subID)
	r, err := c.callServiceLocked(SvcPublishReq, SvcPublishResp, body.Bytes())
	if err != nil {
		return nil, err
	}
	if _, err := readUint32(r); err != nil {
		return nil, err
	}
	count, err := readUint32(r)
	if err != nil {
		return nil, err
	}
	changes := make([]DataChangeItem, 0, count)
	for i := uint32(0); i < count; i++ {
		ch, err1 := readUint32(r)
		nid, _, err2 := readString(r)
		val, err3 := DecodeVariant(r)
		srcTS, err4 := readInt64(r)
		srvTS, err5 := readInt64(r)
		ovf, err6 := readUint32(r)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil || err6 != nil {
			return nil, commsIOFmt("Publish 通知项解码失败", "数据不完整", "完整 DataChangeItem")
		}
		changes = append(changes, DataChangeItem{
			ClientHandle:    ch,
			NodeID:          nid,
			Value:           val,
			SourceTimestamp: srcTS,
			ServerTimestamp: srvTS,
			OverflowCount:   ovf,
		})
	}
	return changes, nil
}

func (c *Client) deleteSubscription(subID uint32) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil
	}
	var body bytes.Buffer
	writeUint32(&body, subID)
	_, err := c.callServiceLocked(SvcDeleteSubscriptionsReq, SvcDeleteSubscriptionsResp, body.Bytes())
	return err
}
