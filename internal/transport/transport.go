// Package transport defines the transport-neutral contract shared by the
// controller and concrete transports. WebSocket and MQTT are the first
// implementations; future WSS or other transports only need to report
// connection events and records to a Handler and implement Transport.
package transport

import "uspdesk/internal/usp/pb"

// ConnType identifies the transport family of an Agent connection.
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

// ConnInfo identifies one open transport connection of an Agent.
type ConnInfo struct {
	ID         string
	Type       ConnType
	RemoteAddr string
}

// Handler receives connection lifecycle events and decoded USP Records.
// OnOpen, OnRecord and OnClose for one connection are invoked sequentially.
type Handler interface {
	OnOpen(conn ConnInfo)
	OnRecord(conn ConnInfo, rec *pb.Record, raw []byte)
	OnClose(conn ConnInfo, err error)
}

// Transport is the controller-facing command surface of a transport server.
// target is transport-specific: a WebSocket connection ID or an MQTT client ID
// for Evict, and a WebSocket connection ID or an MQTT subscribed topic for Send.
type Transport interface {
	Send(target string, payload []byte) error
	Evict(target string, reason CloseReason, detail string)
}
