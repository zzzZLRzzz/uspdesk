// Package transport defines the transport-neutral connection contract shared by
// the controller and concrete transports. WebSocket is the first
// implementation; future WSS, MQTT or other transports only need to adapt
// their connections to Conn and deliver decoded records to Handler.
package transport

import "uspdesk/internal/usp/pb"

// ConnType identifies the transport family of a long-lived Agent connection.
type ConnType string

const (
	ConnTypeWS   ConnType = "ws"
	ConnTypeMQTT ConnType = "mqtt"
)

// CloseReason is a transport-neutral reason for closing a connection. Each
// transport implementation maps it to its own protocol-specific close code.
type CloseReason int

const (
	CloseNormal CloseReason = iota
	ClosePolicyViolation
)

// Conn is one Agent connection owned by a transport. Implementations must be
// comparable (use a pointer receiver type) because the controller keys
// long-lived connections by Conn.Type() and Conn.ID().
type Conn interface {
	ID() string
	Type() ConnType
	RemoteAddr() string
	SendBinary(data []byte) error
	Close(reason CloseReason, detail string)
}

// Handler receives connection lifecycle events and decoded USP Records.
// OnOpen, OnRecord and OnClose for one connection are invoked sequentially.
type Handler interface {
	OnOpen(c Conn)
	OnRecord(c Conn, rec *pb.Record, raw []byte)
	OnClose(c Conn, err error)
}
