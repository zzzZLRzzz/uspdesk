package usp

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"uspdesk/internal/entity"
	"uspdesk/internal/usp/msg"
	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

var errConnectionClosed = errors.New("device connection closed")

func (s *Service) OnRecord(conn entity.ConnInfo, rec *pb.Record, raw []byte) {
	// Trace every inbound record, including malformed or ignored ones, so the
	// record log is complete for protocol debugging.
	s.mu.Lock()
	deviceID, known := s.sessions.ConnEndpoint(conn.Ref())
	if !known {
		s.mu.Unlock()
		return
	}
	if deviceID == "" {
		deviceID = rec.GetFromId()
	}
	s.traceAdd("in", conn.ID, deviceID, rec, len(raw))
	s.mu.Unlock()

	rtype := record.RecordTypeName(rec)
	if err := record.ValidateEnvelope(rec); err != nil {
		s.log.Warn("ignoring record with invalid envelope", "err", err, "type", rtype)
		return
	}
	fromID, toID := rec.FromId, rec.ToId
	if fromID == s.endpointID {
		s.log.Warn("rejecting peer using controller endpoint id as from_id", "from_id", fromID)
		s.mu.Lock()
		s.sessions.RemoveConn(conn.Ref())
		s.evict(conn.Ref(), conn.ID, entity.ClosePolicyViolation, "from_id equals controller endpoint id")
		s.mu.Unlock()
		return
	}
	if toID != s.endpointID {
		s.log.Debug("ignoring record addressed to another endpoint", "to_id", toID)
		return
	}
	if err := entity.ValidateEndpointID(fromID); err != nil {
		s.log.Warn("ignoring record with invalid from_id", "from_id", fromID, "err", err)
		return
	}

	s.mu.Lock()
	bound, known := s.sessions.ConnEndpoint(conn.Ref())
	if !known {
		s.mu.Unlock()
		return
	}
	if bound != "" && bound == fromID && rec.Version != "" {
		key := entity.SessionKey{ConnType: conn.Type, EndpointID: bound}
		if st, ok := s.sessions.GetSession(key); ok && st.ConnID == conn.ID && st.Secure == conn.Secure {
			st.USPVersion = rec.Version
			s.sessions.PutSession(key, st)
		}
	}
	switch rt := rec.RecordType.(type) {
	case *pb.Record_WebsocketConnect:
		if conn.Type != entity.ConnTypeWS {
			s.log.Debug("ignoring websocket_connect on non-WS transport", "conn_type", conn.Type)
		} else {
			s.handleWSConnectLocked(conn, rec)
		}
	case *pb.Record_MqttConnect:
		if conn.Type != entity.ConnTypeMQTT {
			s.log.Debug("ignoring mqtt_connect on non-MQTT transport", "conn_type", conn.Type)
		} else {
			s.handleMQTTConnectLocked(conn, rec, rt.MqttConnect)
		}
	case *pb.Record_Disconnect:
		d := rt.Disconnect
		s.handleDisconnectLocked(conn, fromID, d.GetReason(), d.GetReasonCode())
	case *pb.Record_NoSessionContext:
		s.handleNoSessionLocked(conn, fromID, rt.NoSessionContext.GetPayload())
	case *pb.Record_SessionContext:
		s.log.Debug("session_context record ignored (not implemented)", "device", fromID)
	default:
		s.log.Debug("ignoring unsupported record type", "type", rtype, "device", fromID)
	}
	s.mu.Unlock()
}

func (s *Service) handleWSConnectLocked(conn entity.ConnInfo, rec *pb.Record) {
	fromID := rec.FromId
	ref := conn.Ref()
	bound, known := s.sessions.ConnEndpoint(ref)
	if !known {
		return
	}
	if bound != "" && bound != fromID {
		s.log.Warn("endpoint id changed on an existing connection; closing", "old", bound, "new", fromID)
		s.sessions.RemoveConn(ref)
		s.evict(conn.Ref(), conn.ID, entity.ClosePolicyViolation, "endpoint id changed on connection")
		return
	}
	key := entity.SessionKey{ConnType: conn.Type, EndpointID: fromID}
	st, hasSession := s.sessions.GetSession(key)
	if hasSession && st.ConnID != "" && (st.ConnID != conn.ID || st.Secure != conn.Secure) {
		if conn.SessionPolicy == entity.SessionPolicyReject {
			s.log.Warn("rejecting new connection: endpoint already connected", "device", fromID, "existing_conn", st.ConnID, "new_conn", conn.ID)
			s.sessions.RemoveConn(ref)
			s.evict(conn.Ref(), conn.ID, entity.ClosePolicyViolation, "endpoint already connected")
			return
		}
		oldConnID := st.ConnID
		oldRef := entity.ConnRef{Type: conn.Type, Secure: st.Secure, ID: oldConnID}
		s.sessions.RemoveConn(oldRef)
		s.log.Info("replacing existing connection for endpoint", "device", fromID, "old_conn", oldConnID, "old_secure", st.Secure, "new_conn", conn.ID, "new_secure", conn.Secure)
		s.evict(oldRef, oldConnID, entity.CloseNormal, "replaced by new connection")
		s.failPendingLocked(conn.Type, fromID, pendingResult{err: errors.New("device reconnected"), status: "disconnected"})
	}
	if !hasSession {
		st = entity.Session{EndpointID: fromID}
	}
	s.sessions.SetConnEndpoint(ref, fromID)
	st.ConnID = conn.ID
	st.Secure = conn.Secure
	st.MTPConnStatus = true
	st.USPVersion = rec.Version
	st.RemoteAddr = conn.RemoteAddr
	st.ConnectedAt = time.Now()
	st.SessionMode = entity.SessionModeNoSessionContext
	s.sessions.PutSession(key, st)
	s.log.Info(fmt.Sprintf("device %s connected over %s, secure=%t, remote=%s, conn=%s, record_version=%s", fromID, conn.Type, conn.Secure, st.RemoteAddr, conn.ID, rec.Version))
}

func (s *Service) handleMQTTConnectLocked(conn entity.ConnInfo, rec *pb.Record, mqttConnect *pb.MQTTConnectRecord) {
	fromID := rec.FromId
	replyTopic := mqttConnect.GetSubscribedTopic()
	if replyTopic == "" || strings.ContainsAny(replyTopic, "+#") {
		s.log.Warn("ignoring mqtt_connect with invalid subscribed_topic", "device", fromID, "topic", replyTopic)
		return
	}
	ref := conn.Ref()
	bound, known := s.sessions.ConnEndpoint(ref)
	if !known {
		return
	}
	if bound != "" && bound != fromID {
		s.log.Warn("endpoint id changed on an existing MQTT client; evicting", "old", bound, "new", fromID, "client_id", conn.ID)
		s.sessions.RemoveConn(ref)
		s.evict(conn.Ref(), conn.ID, entity.ClosePolicyViolation, "endpoint id changed on connection")
		return
	}
	key := entity.SessionKey{ConnType: conn.Type, EndpointID: fromID}
	st, hasSession := s.sessions.GetSession(key)
	if hasSession && st.ConnID != "" && (st.ConnID != conn.ID || st.Secure != conn.Secure) {
		if conn.SessionPolicy == entity.SessionPolicyReject {
			s.log.Warn("rejecting new MQTT connection: endpoint already connected", "device", fromID, "existing_client", st.ConnID, "new_client", conn.ID)
			s.sessions.RemoveConn(ref)
			s.evict(conn.Ref(), conn.ID, entity.ClosePolicyViolation, "endpoint already connected")
			return
		}
		oldClientID := st.ConnID
		oldRef := entity.ConnRef{Type: conn.Type, Secure: st.Secure, ID: oldClientID}
		s.sessions.RemoveConn(oldRef)
		s.log.Info("replacing existing MQTT connection for endpoint", "device", fromID, "old_client", oldClientID, "old_secure", st.Secure, "new_client", conn.ID, "new_secure", conn.Secure)
		s.evict(oldRef, oldClientID, entity.CloseNormal, "replaced by new connection")
		s.failPendingLocked(conn.Type, fromID, pendingResult{err: errors.New("device reconnected"), status: "disconnected"})
	}
	if !hasSession {
		st = entity.Session{EndpointID: fromID}
	}
	s.sessions.SetConnEndpoint(ref, fromID)
	st.ConnID = conn.ID
	st.Secure = conn.Secure
	st.ReplyTopic = replyTopic
	st.MTPConnStatus = true
	st.USPVersion = rec.Version
	st.RemoteAddr = conn.RemoteAddr
	st.ConnectedAt = time.Now()
	st.SessionMode = entity.SessionModeNoSessionContext
	s.sessions.PutSession(key, st)
	s.log.Info(fmt.Sprintf("device %s connected over %s, secure=%t, remote=%s, client_id=%s, topic=%s, record_version=%s", fromID, conn.Type, conn.Secure, st.RemoteAddr, conn.ID, replyTopic, rec.Version))
}

func (s *Service) handleDisconnectLocked(conn entity.ConnInfo, fromID, reason string, reasonCode uint32) {
	bound, known := s.sessions.ConnEndpoint(conn.Ref())
	if !known || bound == "" || bound != fromID {
		s.log.Debug("ignoring disconnect record without established connect", "device", fromID, "conn_type", conn.Type)
		return
	}
	key := entity.SessionKey{ConnType: conn.Type, EndpointID: fromID}
	st, ok := s.sessions.GetSession(key)
	if !ok || st.ConnID != conn.ID || st.Secure != conn.Secure || !st.MTPConnStatus {
		s.log.Debug("ignoring disconnect record without established connect", "device", fromID, "conn_type", conn.Type)
		return
	}
	st.MTPConnStatus = false
	st.ConnectedAt = time.Time{}
	s.sessions.PutSession(key, st)
	s.failPendingLocked(conn.Type, fromID, pendingResult{err: errors.New("received Disconnect record"), status: "disconnected"})
	s.log.Info("received disconnect record; session cleared, long connection kept open", "device", fromID, "conn_type", conn.Type, "reason_code", reasonCode, "reason", reason)
}

func (s *Service) failPendingLocked(ct entity.ConnType, deviceID string, res pendingResult) {
	for id, pc := range s.pending {
		if pc.connType == ct && pc.deviceID == deviceID {
			delete(s.pending, id)
			pc.deliver(res)
		}
	}
}

func (s *Service) currentEndpointLocked(conn entity.ConnInfo) (string, entity.Session, bool) {
	bound, known := s.sessions.ConnEndpoint(conn.Ref())
	if !known || bound == "" {
		return "", entity.Session{}, false
	}
	st, ok := s.sessions.GetSession(entity.SessionKey{ConnType: conn.Type, EndpointID: bound})
	if !ok || st.ConnID != conn.ID || st.Secure != conn.Secure || !st.MTPConnStatus {
		return "", entity.Session{}, false
	}
	return bound, st, true
}

func (s *Service) handleNoSessionLocked(conn entity.ConnInfo, fromID string, payload []byte) {
	bound, st, ok := s.currentEndpointLocked(conn)
	if !ok || bound != fromID {
		s.log.Debug("ignoring no_session_context before connect", "device", fromID, "conn_type", conn.Type)
		return
	}
	if len(payload) == 0 {
		s.log.Debug("ignoring empty no_session_context payload", "device", fromID)
		return
	}
	m := &pb.Msg{}
	if err := proto.Unmarshal(payload, m); err != nil {
		s.log.Warn("ignoring undecodable usp.Msg payload", "device", fromID, "err", err)
		return
	}
	if m.Body == nil {
		s.log.Debug("ignoring usp.Msg without body", "device", fromID)
		return
	}
	switch b := m.Body.MsgBody.(type) {
	case *pb.Body_Response, *pb.Body_Error:
		s.completePendingLocked(m)
	case *pb.Body_Request:
		if b.Request != nil && b.Request.GetNotify() != nil {
			s.handleNotifyLocked(conn.Type, st, m, b.Request.GetNotify())
		} else {
			s.log.Debug("ignoring inbound request from agent (not supported yet)", "device", fromID)
		}
	default:
		_ = b
	}
}

func (s *Service) completePendingLocked(m *pb.Msg) {
	if m.Header == nil {
		s.log.Debug("ignoring response without header")
		return
	}
	pc, ok := s.pending[m.Header.MsgId]
	if !ok {
		s.log.Debug("ignoring response for unknown msg_id", "msg_id", m.Header.MsgId)
		return
	}
	delete(s.pending, pc.msgID)
	pc.deliver(pendingResult{response: m})
}

// handleNotifyLocked replies with NotifyResp when requested and logs the
// notification. Caller must hold s.mu.
func (s *Service) handleNotifyLocked(connType entity.ConnType, st entity.Session, reqMsg *pb.Msg, n *pb.Notify) {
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
			rec := record.NewNoSession(st.EndpointID, s.endpointID, payload)
			rec.Version = s.outboundVersionLocked(st)
			if err := s.sendRecordLocked(connType, st, rec); err != nil {
				s.log.Warn("failed to send NotifyResp", "device", st.EndpointID, "err", err)
			}
		}
	}
	s.log.Debug("received notification", "device", st.EndpointID, "json", msg.PrettyJSON(reqMsg))
}
