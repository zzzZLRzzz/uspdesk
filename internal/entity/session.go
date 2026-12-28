package entity

import "time"

// SessionMode is the MTP session mode advertised by an Agent session.
type SessionMode string

const (
	SessionModeNoSessionContext SessionMode = "no_session_context"
)

// SessionKey identifies the MTP state of one endpoint on one transport. The
// same endpoint may have independent WS and MQTT sessions at the same time.
type SessionKey struct {
	ConnType   ConnType
	EndpointID string
}

// Session is the MTP session state of one endpoint on one transport. It
// outlives the long connection so offline endpoints remain listed.
type Session struct {
	EndpointID    string
	ConnID        string // WS: WebSocket connection ID; MQTT: MQTT client ID
	Secure        bool   // Connection belongs to the TLS transport (wss/mqtts)
	ReplyTopic    string // MQTT: subscribed topic advertised in MQTTConnectRecord
	MTPConnStatus bool
	USPVersion    string
	RemoteAddr    string
	ConnectedAt   time.Time
	SessionMode   SessionMode
}

// SendTarget returns the transport-specific address used to publish records
// to this session: the subscribed topic for MQTT, the connection ID for WS.
func (s *Session) SendTarget(connType ConnType) string {
	if connType.RequiresReplyDestination() {
		return s.ReplyTopic
	}
	return s.ConnID
}
