package entity

// ConnType identifies the MTP family of an Agent connection. Plain and TLS
// variants share the same ConnType: an endpoint has at most one WS/WSS
// session and at most one MQTT/MQTTS session.
type ConnType string

const (
	ConnTypeWS   ConnType = "ws"
	ConnTypeMQTT ConnType = "mqtt"
)

// AllConnTypes returns every supported MTP family in stable display order.
// Callers that iterate transports or validate a ConnType should use this
// instead of hardcoding the list, so a new MTP is enabled in one place.
func AllConnTypes() []ConnType {
	return []ConnType{ConnTypeWS, ConnTypeMQTT}
}

// IsValidConnType reports whether ct is a supported MTP family.
func IsValidConnType(ct ConnType) bool {
	for _, known := range AllConnTypes() {
		if ct == known {
			return true
		}
	}
	return false
}

// RequiresReplyDestination reports whether the transport addresses an Agent
// through a reply destination advertised in its connect record (MQTT topic,
// later STOMP destination) instead of the connection ID.
func (ct ConnType) RequiresReplyDestination() bool {
	return ct == ConnTypeMQTT
}

// TransportID identifies a concrete transport server instance. Type is the
// MTP family used by sessions and the API; Secure selects the plain or TLS
// listener (ws/wss, mqtt/mqtts).
type TransportID struct {
	Type   ConnType
	Secure bool
}

// CloseReason is a transport-neutral reason for closing a connection.
type CloseReason int

const (
	CloseNormal CloseReason = iota
	ClosePolicyViolation
)

// SessionPolicy controls how a new connection for an endpoint that already
// has an active session on the same transport family is handled.
type SessionPolicy string

const (
	SessionPolicyReplace SessionPolicy = "replace"
	SessionPolicyReject  SessionPolicy = "reject"
)

// ConnInfo identifies one open transport connection of an Agent.
type ConnInfo struct {
	ID            string
	Type          ConnType
	Secure        bool
	RemoteAddr    string
	SessionPolicy SessionPolicy
}

// TransportID returns the concrete transport server that owns this connection.
func (c ConnInfo) TransportID() TransportID {
	return TransportID{Type: c.Type, Secure: c.Secure}
}

// Ref returns the stable connection reference used by session indexes.
func (c ConnInfo) Ref() ConnRef {
	return ConnRef{Type: c.Type, Secure: c.Secure, ID: c.ID}
}

// ConnRef identifies one connection within its transport family and concrete
// server instance (plain or TLS).
type ConnRef struct {
	Type   ConnType
	Secure bool
	ID     string
}

// TransportID returns the concrete transport server for this connection.
func (r ConnRef) TransportID() TransportID {
	return TransportID{Type: r.Type, Secure: r.Secure}
}
