package record

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"uspdesk/internal/usp/pb"
)

const (
	DefaultVersion = "1.5"
	// SupportedVersions is the comma-separated list advertised in
	// GetSupportedProtocol responses. Every version uses the same additive
	// protobuf schema, so the controller can encode messages for all of them.
	SupportedVersions = "1.0,1.1,1.2,1.3,1.4,1.5"
)

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

// OutboundVersion returns the Record.version to use for a device that declared
// declaredVersion. Versions newer than ours are capped to DefaultVersion. Empty
// or malformed declarations fall back to DefaultVersion with ok=false so
// callers can log the anomaly.
func OutboundVersion(declaredVersion string) (string, bool) {
	v := strings.TrimSpace(declaredVersion)
	if !versionPattern.MatchString(v) {
		return DefaultVersion, false
	}
	parts := strings.SplitN(v, ".", 2)
	major, errMajor := strconv.Atoi(parts[0])
	minor, errMinor := strconv.Atoi(parts[1])
	if errMajor != nil || errMinor != nil || major != 1 || minor < 0 {
		return DefaultVersion, false
	}
	const maxMinor = 5
	if minor > maxMinor {
		return DefaultVersion, false
	}
	return fmt.Sprintf("1.%d", minor), true
}

// VersionAtLeast reports whether version supports features introduced in
// wantMajor.wantMinor. Unknown versions are treated as DefaultVersion.
func VersionAtLeast(version string, wantMajor, wantMinor int) bool {
	v, _ := OutboundVersion(version)
	parts := strings.SplitN(v, ".", 2)
	major, _ := strconv.Atoi(parts[0])
	minor, _ := strconv.Atoi(parts[1])
	if major != wantMajor {
		return major > wantMajor
	}
	return minor >= wantMinor
}

func NewWebSocketConnect(toID, fromID string) *pb.Record {
	return &pb.Record{
		Version:         DefaultVersion,
		ToId:            toID,
		FromId:          fromID,
		PayloadSecurity: pb.Record_PLAINTEXT,
		RecordType:      &pb.Record_WebsocketConnect{WebsocketConnect: &pb.WebSocketConnectRecord{}},
	}
}

func NewMQTTConnect(toID, fromID, subscribedTopic string) *pb.Record {
	return &pb.Record{
		Version:         DefaultVersion,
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
		Version:         DefaultVersion,
		ToId:            toID,
		FromId:          fromID,
		PayloadSecurity: pb.Record_PLAINTEXT,
		RecordType:      &pb.Record_NoSessionContext{NoSessionContext: &pb.NoSessionContextRecord{Payload: payload}},
	}
}

func NewDisconnect(toID, fromID, reason string, reasonCode uint32) *pb.Record {
	return &pb.Record{
		Version:         DefaultVersion,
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
