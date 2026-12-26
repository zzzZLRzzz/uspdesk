package entity

// ConnType identifies the transport family of an Agent connection.
type ConnType string

const (
	ConnTypeWS   ConnType = "ws"
	ConnTypeMQTT ConnType = "mqtt"
)

// CloseReason is a transport-neutral reason for closing a connection.
type CloseReason int

const (
	CloseNormal CloseReason = iota
	ClosePolicyViolation
)

// SessionPolicy controls how a new connection for an endpoint that already
// has an active session on the same transport is handled.
type SessionPolicy string

const (
	SessionPolicyReplace SessionPolicy = "replace"
	SessionPolicyReject  SessionPolicy = "reject"
)

// ConnInfo identifies one open transport connection of an Agent.
type ConnInfo struct {
	ID            string
	Type          ConnType
	RemoteAddr    string
	SessionPolicy SessionPolicy
}

// Ref returns the stable connection reference used by session indexes.
func (c ConnInfo) Ref() ConnRef {
	return ConnRef{Type: c.Type, ID: c.ID}
}

// ConnRef identifies one connection within its transport family.
type ConnRef struct {
	Type ConnType
	ID   string
}
