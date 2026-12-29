package usp

import (
	"encoding/json"
	"errors"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"uspdesk/internal/entity"
	"uspdesk/internal/usp/msg"
	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

// outboundVersionLocked returns the USP Record version to send to st.
// Versions outside 1.0-1.5 fall back to record.DefaultVersion with a warning.
// Caller must hold s.mu.
func (s *Service) outboundVersionLocked(st entity.Session) string {
	v, ok := record.OutboundVersion(st.USPVersion)
	if !ok {
		s.log.Warn("device USP version is missing or unsupported; falling back to default record version",
			"device", st.EndpointID, "declared_version", st.USPVersion, "fallback_version", v)
	}
	return v
}

// sendRecordLocked marshals rec and hands it to the transport. The destination
// is derived from the session binding. It returns the trace item for the
// outbound record instead of storing it, so the caller can render and store
// the trace after releasing s.mu. Caller must hold s.mu.
func (s *Service) sendRecordLocked(connType entity.ConnType, st entity.Session, rec *pb.Record) (traceItem, error) {
	b, err := proto.Marshal(rec)
	if err != nil {
		return traceItem{}, err
	}
	item := traceItem{direction: "out", connID: st.ConnID, deviceID: st.EndpointID, rec: rec, size: len(b)}
	if s.transports == nil {
		return item, errors.New("transport not registered: " + string(connType))
	}
	ref := entity.ConnRef{Type: connType, Secure: st.Secure, ID: st.ConnID}
	return item, s.transports.Send(ref, st.SendTarget(connType), b)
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

// traceItem describes one record trace entry whose JSON rendering is deferred
// until s.mu is released.
type traceItem struct {
	direction string
	connID    string
	deviceID  string
	rec       *pb.Record
	size      int
}

// addTrace renders and stores a trace entry. It must be called without s.mu
// held: traceContent performs protobuf/JSON encoding that can be expensive for
// large payloads. Publishing is non-blocking; a full queue drops the entry.
func (s *Service) addTrace(item traceItem) {
	if item.rec == nil {
		return
	}
	err := s.history.PublishTrace(entity.TraceEntry{
		ID:          s.traceSeq.Add(1),
		Time:        time.Now(),
		Direction:   item.direction,
		ConnID:      item.connID,
		DeviceID:    item.deviceID,
		FromID:      item.rec.GetFromId(),
		ToID:        item.rec.GetToId(),
		RecordType:  record.RecordTypeName(item.rec),
		MessageType: msg.RecordMessageType(item.rec),
		Size:        item.size,
		ContentJSON: traceContent(item.rec),
	})
	if err != nil {
		s.log.Debug("failed to publish trace entry", "err", err, "device", item.deviceID)
	}
}
