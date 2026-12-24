package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"uspdesk/internal/endpointid"
	"uspdesk/internal/transport"
	"uspdesk/internal/usp/msg"
	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

const (
	HistoryCapacity = 500
	TraceCapacity   = 2000
	DefaultTimeout  = 10 * time.Second
	MaxTimeout      = 2 * time.Minute
)

type DeviceDTO struct {
	EndpointID     string             `json:"endpoint_id"`
	ConnType       transport.ConnType `json:"conn_type"`
	LongConnStatus bool               `json:"long_conn_status"`
	MTPConnStatus  bool               `json:"mtp_conn_status"`
	RemoteAddr     string             `json:"remote_addr"`
	ConnectedAt    *time.Time         `json:"connected_at,omitempty"`
	SessionMode    string             `json:"session_mode"`
	Version        string             `json:"version,omitempty"`
}

type HistoryEntry struct {
	ID           string    `json:"id"`
	DeviceID     string    `json:"device_id"`
	Op           string    `json:"op"`
	MsgID        string    `json:"msg_id"`
	OK           bool      `json:"ok"`
	Status       string    `json:"status"`
	ErrorCode    uint32    `json:"error_code,omitempty"`
	ErrorMsg     string    `json:"error_msg,omitempty"`
	RequestJSON  string    `json:"request_json,omitempty"`
	ResponseJSON string    `json:"response_json,omitempty"`
	DurationMS   int64     `json:"duration_ms"`
	CreatedAt    time.Time `json:"created_at"`
}

type TraceEntry struct {
	ID          uint64    `json:"id"`
	Time        time.Time `json:"time"`
	Direction   string    `json:"direction"`
	ConnID      string    `json:"conn_id,omitempty"`
	DeviceID    string    `json:"device_id,omitempty"`
	FromID      string    `json:"from_id,omitempty"`
	ToID        string    `json:"to_id,omitempty"`
	RecordType  string    `json:"record_type"`
	Size        int       `json:"size"`
	ContentJSON string    `json:"content_json,omitempty"`
}

// RequestError maps request setup failures to HTTP status codes in the API layer.
type RequestError struct {
	Status  int
	Message string
}

func (e *RequestError) Error() string { return e.Message }

type Options struct {
	Policy string
	Logger *slog.Logger
}

type pendingResult struct {
	response *pb.Msg
	err      error
	status   string
}

type pendingCall struct {
	reqID       string
	msgID       string
	connType    transport.ConnType
	deviceID    string
	op          string
	requestJSON string
	createdAt   time.Time
	respCh      chan pendingResult
}

func (p *pendingCall) deliver(r pendingResult) {
	select {
	case p.respCh <- r:
	default:
	}
}

// endpointState is the MTP session state of one endpoint on one transport.
// It outlives the long connection so offline endpoints remain listed.
type endpointState struct {
	EndpointID    string
	ConnID        string // WS: WebSocket connection ID; MQTT: MQTT client ID
	ReplyTopic    string // MQTT: subscribed topic advertised in MQTTConnectRecord
	MTPConnStatus bool
	USPVersion    string
	RemoteAddr    string
	ConnectedAt   time.Time
	SessionMode   string
}

type Controller struct {
	endpointID string
	policy     string
	log        *slog.Logger

	transports map[transport.ConnType]transport.Transport

	mu sync.Mutex
	// wsConnIndexMap maps an open WS connection to the Endpoint ID bound to
	// it (empty before a valid Connect record). It is the reverse lookup used
	// when the transport reports a close by connection ID.
	// key: WS connection ID, value: endpointID
	wsConnIndexMap map[string]string
	// mqttConnIndexMap maps an open MQTT client to the Endpoint ID bound to
	// it (empty before a valid Connect record). It is the reverse lookup used
	// when the transport reports a close by client ID.
	// key: MQTT client ID, value: endpointID
	mqttConnIndexMap map[string]string
	// wsMTPMap holds per-transport MTP session state for the WebSocket
	// transport. Presence with a non-empty ConnID identifies the current
	// connection and drives single-session replace/reject decisions.
	// key: endpointID, value: *endpointState
	wsMTPMap map[string]*endpointState
	// mqttMTPMap holds per-transport MTP session state for the MQTT
	// transport. Presence with a non-empty ConnID identifies the current
	// connection and drives single-session replace/reject decisions.
	// key: endpointID, value: *endpointState
	mqttMTPMap map[string]*endpointState
	// pending holds every in-flight request.
	// key: msg_id, value: *pendingCall
	pending map[string]*pendingCall

	history  *ring[*HistoryEntry]
	trace    *ring[*TraceEntry]
	traceSeq atomic.Uint64
	seq      atomic.Uint64
}

func New(endpointID string, opts Options) *Controller {
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	policy := opts.Policy
	if policy == "" {
		policy = "replace"
	}
	return &Controller{
		endpointID:       endpointID,
		policy:           policy,
		log:              log,
		transports:       make(map[transport.ConnType]transport.Transport),
		wsConnIndexMap:   make(map[string]string),
		mqttConnIndexMap: make(map[string]string),
		wsMTPMap:         make(map[string]*endpointState),
		mqttMTPMap:       make(map[string]*endpointState),
		pending:          make(map[string]*pendingCall),
		history:          newRing[*HistoryEntry](HistoryCapacity),
		trace:            newRing[*TraceEntry](TraceCapacity),
	}
}

func (c *Controller) EndpointID() string { return c.endpointID }

// SetTransport registers the transport server used for outbound records and
// evictions of the given connection type.
func (c *Controller) SetTransport(connType transport.ConnType, t transport.Transport) {
	c.mu.Lock()
	c.transports[connType] = t
	c.mu.Unlock()
}

// nextMsgID returns a process-wide unique controller msg_id.
func (c *Controller) nextMsgID() string {
	n := c.seq.Add(1)
	return fmt.Sprintf("c-%d-%d", time.Now().UnixMilli(), n)
}

// ---------- transport callback implementation ----------

var _ transport.Handler = (*Controller)(nil)

func (c *Controller) mtpMap(ct transport.ConnType) map[string]*endpointState {
	switch ct {
	case transport.ConnTypeWS:
		return c.wsMTPMap
	case transport.ConnTypeMQTT:
		return c.mqttMTPMap
	default:
		return nil
	}
}

func (c *Controller) getConnIndexMap(ct transport.ConnType) map[string]string {
	switch ct {
	case transport.ConnTypeWS:
		return c.wsConnIndexMap
	case transport.ConnTypeMQTT:
		return c.mqttConnIndexMap
	default:
		return nil
	}
}

// otherMTPMapHas reports whether deviceID is known on a transport other than ct.
func (c *Controller) otherMTPMapHas(ct transport.ConnType, deviceID string) bool {
	if ct != transport.ConnTypeWS && c.wsMTPMap[deviceID] != nil {
		return true
	}
	if ct != transport.ConnTypeMQTT && c.mqttMTPMap[deviceID] != nil {
		return true
	}
	return false
}

func (c *Controller) evict(ct transport.ConnType, target string, reason transport.CloseReason, detail string) {
	if t := c.transports[ct]; t != nil {
		t.Evict(target, reason, detail)
	}
}

func (c *Controller) OnOpen(conn transport.ConnInfo) {
	c.mu.Lock()
	if connIndexMap := c.getConnIndexMap(conn.Type); connIndexMap != nil {
		if _, exists := connIndexMap[conn.ID]; !exists {
			connIndexMap[conn.ID] = ""
		}
	}
	c.mu.Unlock()
}

func (c *Controller) OnClose(conn transport.ConnInfo, err error) {
	var deviceID string
	c.mu.Lock()
	if connIndexMap := c.getConnIndexMap(conn.Type); connIndexMap != nil {
		deviceID = connIndexMap[conn.ID]
		delete(connIndexMap, conn.ID)
	}
	if deviceID != "" {
		if states := c.mtpMap(conn.Type); states != nil {
			if st := states[deviceID]; st != nil && st.ConnID == conn.ID {
				st.ConnID = ""
				st.ReplyTopic = ""
				st.MTPConnStatus = false
				st.ConnectedAt = time.Time{}
				c.failPendingLocked(conn.Type, deviceID, pendingResult{err: errors.New("device connection closed"), status: "disconnected"})
			}
		}
	}
	c.mu.Unlock()
	if deviceID != "" {
		c.log.Info("device disconnected", "device", deviceID, "conn_type", conn.Type, "err", err)
	}
}

func (c *Controller) OnRecord(conn transport.ConnInfo, rec *pb.Record, raw []byte) {
	// Trace every inbound record, including malformed or ignored ones, so the
	// record log is complete for protocol debugging.
	c.mu.Lock()
	connIndexMap := c.getConnIndexMap(conn.Type)
	deviceID, known := connIndexMap[conn.ID]
	if !known {
		c.mu.Unlock()
		return
	}
	if deviceID == "" {
		deviceID = rec.GetFromId()
	}
	c.traceAdd("in", conn.ID, deviceID, rec, len(raw))
	c.mu.Unlock()

	rtype := record.RecordTypeName(rec)
	if err := record.ValidateEnvelope(rec); err != nil {
		c.log.Warn("ignoring record with invalid envelope", "err", err, "type", rtype)
		return
	}
	fromID, toID := rec.FromId, rec.ToId
	if fromID == c.endpointID {
		c.log.Warn("rejecting peer using controller endpoint id as from_id", "from_id", fromID)
		c.mu.Lock()
		delete(connIndexMap, conn.ID)
		c.evict(conn.Type, conn.ID, transport.ClosePolicyViolation, "from_id equals controller endpoint id")
		c.mu.Unlock()
		return
	}
	if toID != c.endpointID {
		c.log.Debug("ignoring record addressed to another endpoint", "to_id", toID)
		return
	}
	if err := endpointid.Validate(fromID); err != nil {
		c.log.Warn("ignoring record with invalid from_id", "from_id", fromID, "err", err)
		return
	}

	c.mu.Lock()
	if _, known = connIndexMap[conn.ID]; !known {
		c.mu.Unlock()
		return
	}
	if bound := connIndexMap[conn.ID]; bound != "" && bound == fromID && rec.Version != "" {
		if states := c.mtpMap(conn.Type); states != nil {
			if st := states[bound]; st != nil && st.ConnID == conn.ID {
				st.USPVersion = rec.Version
			}
		}
	}
	switch rt := rec.RecordType.(type) {
	case *pb.Record_WebsocketConnect:
		if conn.Type != transport.ConnTypeWS {
			c.log.Debug("ignoring websocket_connect on non-WS transport", "conn_type", conn.Type)
		} else {
			c.handleWSConnectLocked(conn, rec)
		}
	case *pb.Record_MqttConnect:
		if conn.Type != transport.ConnTypeMQTT {
			c.log.Debug("ignoring mqtt_connect on non-MQTT transport", "conn_type", conn.Type)
		} else {
			c.handleMQTTConnectLocked(conn, rec, rt.MqttConnect)
		}
	case *pb.Record_Disconnect:
		d := rt.Disconnect
		c.handleDisconnectLocked(conn, fromID, d.GetReason(), d.GetReasonCode())
	case *pb.Record_NoSessionContext:
		c.handleNoSessionLocked(conn, fromID, rt.NoSessionContext.GetPayload())
	case *pb.Record_SessionContext:
		c.log.Debug("session_context record ignored (not implemented)", "device", fromID)
	default:
		c.log.Debug("ignoring unsupported record type", "type", rtype, "device", fromID)
	}
	c.mu.Unlock()
}

func (c *Controller) handleWSConnectLocked(conn transport.ConnInfo, rec *pb.Record) {
	fromID := rec.FromId
	connIndexMap := c.wsConnIndexMap
	bound, known := connIndexMap[conn.ID]
	if !known {
		return
	}
	if bound != "" && bound != fromID {
		c.log.Warn("endpoint id changed on an existing connection; closing", "old", bound, "new", fromID)
		delete(connIndexMap, conn.ID)
		c.evict(transport.ConnTypeWS, conn.ID, transport.ClosePolicyViolation, "endpoint id changed on connection")
		return
	}
	st := c.wsMTPMap[fromID]
	if st != nil && st.ConnID != "" && st.ConnID != conn.ID {
		if c.policy == "reject" {
			c.log.Warn("rejecting new connection: endpoint already connected", "device", fromID, "existing_conn", st.ConnID, "new_conn", conn.ID)
			delete(connIndexMap, conn.ID)
			c.evict(transport.ConnTypeWS, conn.ID, transport.ClosePolicyViolation, "endpoint already connected")
			return
		}
		oldConnID := st.ConnID
		delete(connIndexMap, oldConnID)
		c.log.Info("replacing existing connection for endpoint", "device", fromID, "old_conn", oldConnID, "new_conn", conn.ID)
		c.evict(transport.ConnTypeWS, oldConnID, transport.CloseNormal, "replaced by new connection")
		c.failPendingLocked(transport.ConnTypeWS, fromID, pendingResult{err: errors.New("device reconnected"), status: "disconnected"})
	}
	if st == nil {
		st = &endpointState{EndpointID: fromID}
		c.wsMTPMap[fromID] = st
	}
	connIndexMap[conn.ID] = fromID
	st.ConnID = conn.ID
	st.MTPConnStatus = true
	st.USPVersion = rec.Version
	st.RemoteAddr = conn.RemoteAddr
	st.ConnectedAt = time.Now()
	st.SessionMode = "no_session_context"
	c.log.Info("device connected", "device", fromID, "conn_type", conn.Type, "remote", st.RemoteAddr, "conn", conn.ID, "record_version", rec.Version)
}

func (c *Controller) handleMQTTConnectLocked(conn transport.ConnInfo, rec *pb.Record, mqttConnect *pb.MQTTConnectRecord) {
	fromID := rec.FromId
	replyTopic := mqttConnect.GetSubscribedTopic()
	if replyTopic == "" || strings.ContainsAny(replyTopic, "+#") {
		c.log.Warn("ignoring mqtt_connect with invalid subscribed_topic", "device", fromID, "topic", replyTopic)
		return
	}
	connIndexMap := c.mqttConnIndexMap
	bound, known := connIndexMap[conn.ID]
	if !known {
		return
	}
	if bound != "" && bound != fromID {
		c.log.Warn("endpoint id changed on an existing MQTT client; evicting", "old", bound, "new", fromID, "client_id", conn.ID)
		delete(connIndexMap, conn.ID)
		c.evict(transport.ConnTypeMQTT, conn.ID, transport.ClosePolicyViolation, "endpoint id changed on connection")
		return
	}
	st := c.mqttMTPMap[fromID]
	if st != nil && st.ConnID != "" && st.ConnID != conn.ID {
		if c.policy == "reject" {
			c.log.Warn("rejecting new MQTT connection: endpoint already connected", "device", fromID, "existing_client", st.ConnID, "new_client", conn.ID)
			delete(connIndexMap, conn.ID)
			c.evict(transport.ConnTypeMQTT, conn.ID, transport.ClosePolicyViolation, "endpoint already connected")
			return
		}
		oldClientID := st.ConnID
		delete(connIndexMap, oldClientID)
		c.log.Info("replacing existing MQTT connection for endpoint", "device", fromID, "old_client", oldClientID, "new_client", conn.ID)
		c.evict(transport.ConnTypeMQTT, oldClientID, transport.CloseNormal, "replaced by new connection")
		c.failPendingLocked(transport.ConnTypeMQTT, fromID, pendingResult{err: errors.New("device reconnected"), status: "disconnected"})
	}
	if st == nil {
		st = &endpointState{EndpointID: fromID}
		c.mqttMTPMap[fromID] = st
	}
	connIndexMap[conn.ID] = fromID
	st.ConnID = conn.ID
	st.ReplyTopic = replyTopic
	st.MTPConnStatus = true
	st.USPVersion = rec.Version
	st.RemoteAddr = conn.RemoteAddr
	st.ConnectedAt = time.Now()
	st.SessionMode = "no_session_context"
	c.log.Info("device connected", "device", fromID, "conn_type", conn.Type, "remote", st.RemoteAddr, "client_id", conn.ID, "topic", replyTopic, "record_version", rec.Version)
}

func (c *Controller) handleDisconnectLocked(conn transport.ConnInfo, fromID, reason string, reasonCode uint32) {
	connIndexMap := c.getConnIndexMap(conn.Type)
	bound, known := connIndexMap[conn.ID]
	states := c.mtpMap(conn.Type)
	if !known || bound == "" || bound != fromID || states == nil {
		c.log.Debug("ignoring disconnect record without established connect", "device", fromID, "conn_type", conn.Type)
		return
	}
	st := states[fromID]
	if st == nil || st.ConnID != conn.ID || !st.MTPConnStatus {
		c.log.Debug("ignoring disconnect record without established connect", "device", fromID, "conn_type", conn.Type)
		return
	}
	st.MTPConnStatus = false
	st.ConnectedAt = time.Time{}
	c.failPendingLocked(conn.Type, fromID, pendingResult{err: errors.New("received Disconnect record"), status: "disconnected"})
	c.log.Info("received disconnect record; session cleared, long connection kept open", "device", fromID, "conn_type", conn.Type, "reason_code", reasonCode, "reason", reason)
}

func (c *Controller) failPendingLocked(ct transport.ConnType, deviceID string, res pendingResult) {
	for id, pc := range c.pending {
		if pc.connType == ct && pc.deviceID == deviceID {
			delete(c.pending, id)
			pc.deliver(res)
		}
	}
}

func (c *Controller) currentEndpointLocked(conn transport.ConnInfo) (string, *endpointState, bool) {
	connIndexMap := c.getConnIndexMap(conn.Type)
	bound, known := connIndexMap[conn.ID]
	if !known || bound == "" {
		return "", nil, false
	}
	states := c.mtpMap(conn.Type)
	if states == nil {
		return "", nil, false
	}
	st := states[bound]
	if st == nil || st.ConnID != conn.ID || !st.MTPConnStatus {
		return "", nil, false
	}
	return bound, st, true
}

func (c *Controller) handleNoSessionLocked(conn transport.ConnInfo, fromID string, payload []byte) {
	bound, st, ok := c.currentEndpointLocked(conn)
	if !ok || bound != fromID {
		c.log.Debug("ignoring no_session_context before connect", "device", fromID, "conn_type", conn.Type)
		return
	}
	if len(payload) == 0 {
		c.log.Debug("ignoring empty no_session_context payload", "device", fromID)
		return
	}
	m := &pb.Msg{}
	if err := proto.Unmarshal(payload, m); err != nil {
		c.log.Warn("ignoring undecodable usp.Msg payload", "device", fromID, "err", err)
		return
	}
	if m.Body == nil {
		c.log.Debug("ignoring usp.Msg without body", "device", fromID)
		return
	}
	switch b := m.Body.MsgBody.(type) {
	case *pb.Body_Response, *pb.Body_Error:
		c.completePendingLocked(m)
	case *pb.Body_Request:
		if b.Request != nil && b.Request.GetNotify() != nil {
			c.handleNotifyLocked(conn.Type, st, m, b.Request.GetNotify())
		} else {
			c.log.Debug("ignoring inbound request from agent (not supported yet)", "device", fromID)
		}
	default:
		_ = b
	}
}

func (c *Controller) completePendingLocked(m *pb.Msg) {
	if m.Header == nil {
		c.log.Debug("ignoring response without header")
		return
	}
	pc, ok := c.pending[m.Header.MsgId]
	if !ok {
		c.log.Debug("ignoring response for unknown msg_id", "msg_id", m.Header.MsgId)
		return
	}
	delete(c.pending, pc.msgID)
	pc.deliver(pendingResult{response: m})
}

func (c *Controller) handleNotifyLocked(connType transport.ConnType, st *endpointState, reqMsg *pb.Msg, n *pb.Notify) {
	// Reply with NotifyResp when requested so compliant Agents do not retry.
	if n.SendResp || n.GetOnBoardReq() != nil {
		msgID := ""
		if reqMsg.Header != nil {
			msgID = reqMsg.Header.MsgId
		}
		resp := &pb.Msg{
			Header: &pb.Header{MsgId: msgID, MsgType: pb.Header_NOTIFY_RESP},
			Body: &pb.Body{MsgBody: &pb.Body_Response{Response: &pb.Response{
				RespType: &pb.Response_NotifyResp{NotifyResp: &pb.NotifyResp{SubscriptionId: n.SubscriptionId}},
			}}},
		}
		payload, err := proto.Marshal(resp)
		if err == nil {
			rec := record.NewNoSession(st.EndpointID, c.endpointID, payload)
			rec.Version = c.outboundVersionLocked(st)
			if err := c.sendRecordLocked(connType, st, rec); err != nil {
				c.log.Warn("failed to send NotifyResp", "device", st.EndpointID, "err", err)
			}
		}
	}
	c.log.Debug("received notification", "device", st.EndpointID, "json", msg.PrettyJSON(reqMsg))
}

// ---------- outbound requests ----------

// outboundVersionLocked returns the USP Record version to send to st. Versions
// outside 1.0-1.5 fall back to record.DefaultVersion with a warning.
func (c *Controller) outboundVersionLocked(st *endpointState) string {
	v, ok := record.OutboundVersion(st.USPVersion)
	if !ok {
		c.log.Warn("device USP version is missing or unsupported; falling back to default record version",
			"device", st.EndpointID, "declared_version", st.USPVersion, "fallback_version", v)
	}
	return v
}

// SendRequest sends one USP Request over no_session_context on the given
// transport and waits for its Response/Error.
// Setup failures are returned as *RequestError; protocol outcomes are returned in HistoryEntry with nil error.
func (c *Controller) SendRequest(ctx context.Context, connType transport.ConnType, deviceID, opStr string, args json.RawMessage, timeout time.Duration) (*HistoryEntry, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if timeout > MaxTimeout {
		timeout = MaxTimeout
	}
	msgID := c.nextMsgID()
	start := time.Now()

	c.mu.Lock()
	mtpStateMap := c.mtpMap(connType)
	if mtpStateMap == nil {
		c.mu.Unlock()
		return nil, &RequestError{Status: 400, Message: "unsupported transport: " + string(connType)}
	}
	endpointState := mtpStateMap[deviceID]
	if endpointState == nil {
		if c.otherMTPMapHas(connType, deviceID) {
			c.mu.Unlock()
			return nil, &RequestError{Status: 409, Message: "device is not connected over " + string(connType)}
		}
		c.mu.Unlock()
		return nil, &RequestError{Status: 404, Message: "device not found: " + deviceID}
	}
	if !endpointState.MTPConnStatus || endpointState.ConnID == "" {
		c.mu.Unlock()
		return nil, &RequestError{Status: 409, Message: "device is not connected"}
	}
	if connType == transport.ConnTypeMQTT && endpointState.ReplyTopic == "" {
		c.mu.Unlock()
		return nil, &RequestError{Status: 409, Message: "device has no MQTT reply topic"}
	}
	version := c.outboundVersionLocked(endpointState)
	reqMsg, op, err := msg.BuildRequest(opStr, args, msgID, version)
	if err != nil {
		c.mu.Unlock()
		return nil, &RequestError{Status: 400, Message: err.Error()}
	}
	reqJSON := msg.PrettyJSON(reqMsg)
	payload, err := proto.Marshal(reqMsg)
	if err != nil {
		c.mu.Unlock()
		return nil, &RequestError{Status: 500, Message: "failed to marshal request: " + err.Error()}
	}
	pc := &pendingCall{
		reqID:       "req-" + msgID,
		msgID:       msgID,
		connType:    connType,
		deviceID:    deviceID,
		op:          string(op),
		requestJSON: reqJSON,
		createdAt:   time.Now(),
		respCh:      make(chan pendingResult, 1),
	}
	c.pending[msgID] = pc
	rec := record.NewNoSession(deviceID, c.endpointID, payload)
	rec.Version = version
	sendErr := c.sendRecordLocked(connType, endpointState, rec)
	if sendErr != nil {
		delete(c.pending, msgID)
	}
	c.mu.Unlock()

	if sendErr != nil {
		e := &HistoryEntry{
			ID:          pc.reqID,
			DeviceID:    deviceID,
			Op:          string(op),
			MsgID:       msgID,
			OK:          false,
			Status:      "send_failed",
			ErrorMsg:    "send failed: " + sendErr.Error(),
			RequestJSON: reqJSON,
			DurationMS:  time.Since(start).Milliseconds(),
			CreatedAt:   time.Now(),
		}
		c.history.Add(e)
		return e, nil
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var res pendingResult
	finished := false
	select {
	case res = <-pc.respCh:
		finished = true
	case <-timer.C:
		res = pendingResult{err: fmt.Errorf("request timed out after %s", timeout), status: "timeout"}
	case <-ctx.Done():
		res = pendingResult{err: fmt.Errorf("request canceled: %v", ctx.Err()), status: "canceled"}
	}
	if !finished {
		c.mu.Lock()
		if _, still := c.pending[msgID]; still {
			delete(c.pending, msgID)
			c.mu.Unlock()
		} else {
			c.mu.Unlock()
		}
		// Salvage a response that was completed concurrently before our cleanup.
		select {
		case r := <-pc.respCh:
			res = r
		default:
		}
	}

	e := c.buildEntry(pc, res, time.Since(start))
	c.history.Add(e)
	return e, nil
}

func (c *Controller) buildEntry(pc *pendingCall, res pendingResult, duration time.Duration) *HistoryEntry {
	e := &HistoryEntry{
		ID:          pc.reqID,
		DeviceID:    pc.deviceID,
		Op:          pc.op,
		MsgID:       pc.msgID,
		RequestJSON: pc.requestJSON,
		DurationMS:  duration.Milliseconds(),
		CreatedAt:   time.Now(),
	}
	if res.response != nil {
		e.ResponseJSON = msg.PrettyJSON(res.response)
		kind, code, errMsg := msg.Classify(res.response)
		switch kind {
		case msg.ResponseOK:
			e.OK = true
			e.Status = "ok"
		case msg.ResponseError:
			e.Status = "error"
			e.ErrorCode = code
			e.ErrorMsg = errMsg
		default:
			e.Status = "error"
			e.ErrorMsg = errMsg
		}
	}
	if res.err != nil {
		e.OK = false
		if res.status != "" {
			e.Status = res.status
		} else {
			e.Status = "error"
		}
		e.ErrorMsg = res.err.Error()
	}
	return e
}

// sendRecordLocked marshals rec, adds it to the trace and hands it to the
// transport. target is st.ConnID for WS and st.ReplyTopic for MQTT.
func (c *Controller) sendRecordLocked(connType transport.ConnType, endpointState *endpointState, rec *pb.Record) error {
	b, err := proto.Marshal(rec)
	if err != nil {
		return err
	}
	c.traceAdd("out", endpointState.ConnID, endpointState.EndpointID, rec, len(b))
	t := c.transports[connType]
	if t == nil {
		return errors.New("transport not registered: " + string(connType))
	}
	target := endpointState.ConnID
	if connType == transport.ConnTypeMQTT {
		target = endpointState.ReplyTopic
	}
	return t.Send(target, b)
}

// traceContent renders a record as JSON for the trace detail view. For
// no_session_context the envelope is kept and the payload is decoded into the
// usp.Msg JSON; other record types are rendered as the Record itself.
func traceContent(rec *pb.Record) string {
	if rec == nil {
		return ""
	}
	if nsc, ok := rec.RecordType.(*pb.Record_NoSessionContext); ok {
		view := map[string]any{
			"version":          rec.Version,
			"from_id":          rec.FromId,
			"to_id":            rec.ToId,
			"payload_security": rec.PayloadSecurity.String(),
			"record_type":      "no_session_context",
		}
		payload := nsc.NoSessionContext.GetPayload()
		if len(payload) == 0 {
			view["payload_error"] = "empty payload"
		} else {
			m := &pb.Msg{}
			if err := proto.Unmarshal(payload, m); err != nil {
				view["payload_error"] = "decode usp.Msg: " + err.Error()
			} else if raw, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(m); err != nil {
				view["payload_error"] = "encode usp.Msg: " + err.Error()
			} else {
				view["message"] = json.RawMessage(raw)
			}
		}
		b, err := json.MarshalIndent(view, "", "  ")
		if err != nil {
			return ""
		}
		return string(b)
	}
	return msg.PrettyJSON(rec)
}

func (c *Controller) traceAdd(direction, connID, deviceID string, rec *pb.Record, size int) {
	c.trace.Add(&TraceEntry{
		ID:          c.traceSeq.Add(1),
		Time:        time.Now(),
		Direction:   direction,
		ConnID:      connID,
		DeviceID:    deviceID,
		FromID:      rec.GetFromId(),
		ToID:        rec.GetToId(),
		RecordType:  record.RecordTypeName(rec),
		Size:        size,
		ContentJSON: traceContent(rec),
	})
}

// ---------- read APIs ----------

// ListDevices returns one entry per (endpoint, transport) MTP state. The same
// endpoint connected over WS and MQTT therefore appears once per transport
// with independent LongConnStatus and MTPConnStatus values.
func (c *Controller) ListDevices() []DeviceDTO {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]DeviceDTO, 0, len(c.wsMTPMap)+len(c.mqttMTPMap))
	appendStates := func(ct transport.ConnType, states map[string]*endpointState) {
		connIndexMap := c.getConnIndexMap(ct)
		for eid, st := range states {
			if st == nil {
				continue
			}
			dto := DeviceDTO{
				EndpointID:    eid,
				ConnType:      ct,
				MTPConnStatus: st.MTPConnStatus,
				RemoteAddr:    st.RemoteAddr,
				SessionMode:   st.SessionMode,
				Version:       st.USPVersion,
			}
			if st.MTPConnStatus && !st.ConnectedAt.IsZero() {
				t := st.ConnectedAt
				dto.ConnectedAt = &t
			}
			if st.ConnID != "" && connIndexMap[st.ConnID] == eid {
				dto.LongConnStatus = true
			}
			out = append(out, dto)
		}
	}
	appendStates(transport.ConnTypeWS, c.wsMTPMap)
	appendStates(transport.ConnTypeMQTT, c.mqttMTPMap)
	sort.Slice(out, func(i, j int) bool {
		if out[i].MTPConnStatus != out[j].MTPConnStatus {
			return out[i].MTPConnStatus
		}
		if out[i].LongConnStatus != out[j].LongConnStatus {
			return out[i].LongConnStatus
		}
		if out[i].EndpointID != out[j].EndpointID {
			return out[i].EndpointID < out[j].EndpointID
		}
		return out[i].ConnType < out[j].ConnType
	})
	return out
}

func (c *Controller) History(limit int) []*HistoryEntry {
	return c.history.List(limit)
}

func (c *Controller) Trace(limit int) []*TraceEntry {
	return c.trace.List(limit)
}
