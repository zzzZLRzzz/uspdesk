package record

import (
	"errors"
	"fmt"
	"regexp"

	"uspdesk/internal/usp/pb"
)

const Version = "1.5"

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

func NewWebSocketConnect(toID, fromID string) *pb.Record {
	return &pb.Record{
		Version:         Version,
		ToId:            toID,
		FromId:          fromID,
		PayloadSecurity: pb.Record_PLAINTEXT,
		RecordType:      &pb.Record_WebsocketConnect{WebsocketConnect: &pb.WebSocketConnectRecord{}},
	}
}

func NewMQTTConnect(toID, fromID, subscribedTopic string) *pb.Record {
	return &pb.Record{
		Version:         Version,
		ToId:            toID,
		FromId:          fromID,
		PayloadSecurity: pb.Record_PLAINTEXT,
		RecordType: &pb.Record_MqttConnect{MqttConnect: &pb.MQTTConnectRecord{
			Version:         pb.MQTTConnectRecord_V5,
			SubscribedTopic: subscribedTopic,
		}},
	}
}

func NewNoSession(toID, fromID string, payload []byte) *pb.Record {
	return &pb.Record{
		Version:         Version,
		ToId:            toID,
		FromId:          fromID,
		PayloadSecurity: pb.Record_PLAINTEXT,
		RecordType:      &pb.Record_NoSessionContext{NoSessionContext: &pb.NoSessionContextRecord{Payload: payload}},
	}
}

func NewDisconnect(toID, fromID, reason string, reasonCode uint32) *pb.Record {
	return &pb.Record{
		Version:         Version,
		ToId:            toID,
		FromId:          fromID,
		PayloadSecurity: pb.Record_PLAINTEXT,
		RecordType: &pb.Record_Disconnect{Disconnect: &pb.DisconnectRecord{
			Reason:     reason,
			ReasonCode: reasonCode,
		}},
	}
}

// ValidateEnvelope checks the Record envelope fields required by TR-369 4.1.3.1.
func ValidateEnvelope(r *pb.Record) error {
	if r == nil {
		return errors.New("nil record")
	}
	if !versionPattern.MatchString(r.Version) {
		return fmt.Errorf("invalid record version %q", r.Version)
	}
	if r.FromId == "" {
		return errors.New("missing from_id")
	}
	if r.ToId == "" {
		return errors.New("missing to_id")
	}
	if r.PayloadSecurity != pb.Record_PLAINTEXT && r.PayloadSecurity != pb.Record_TLS12 {
		return fmt.Errorf("unknown payload_security %d", r.PayloadSecurity)
	}
	if r.RecordType == nil {
		return errors.New("missing record_type")
	}
	return nil
}

func RecordTypeName(r *pb.Record) string {
	if r == nil || r.RecordType == nil {
		return "none"
	}
	switch r.RecordType.(type) {
	case *pb.Record_NoSessionContext:
		return "no_session_context"
	case *pb.Record_SessionContext:
		return "session_context"
	case *pb.Record_WebsocketConnect:
		return "websocket_connect"
	case *pb.Record_MqttConnect:
		return "mqtt_connect"
	case *pb.Record_StompConnect:
		return "stomp_connect"
	case *pb.Record_UdsConnect:
		return "uds_connect"
	case *pb.Record_Disconnect:
		return "disconnect"
	default:
		return "unknown"
	}
}
