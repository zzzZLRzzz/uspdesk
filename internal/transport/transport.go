// Package transport defines the transport-neutral contract shared by the
// USP use case and concrete transports. WebSocket and MQTT are the first
// implementations; future WSS or other transports only need to report
// connection events and records to a Handler and implement Transport.
package transport

import (
	"uspdesk/internal/entity"
	"uspdesk/internal/usp/pb"
)

// Handler receives connection lifecycle events and decoded USP Records.
// OnOpen, OnRecord and OnClose for one connection are invoked sequentially.
type Handler interface {
	OnOpen(conn entity.ConnInfo)
	OnRecord(conn entity.ConnInfo, rec *pb.Record, raw []byte)
	OnClose(conn entity.ConnInfo, err error)
}

// Transport is the controller-facing command surface of a transport server.
// target is transport-specific: a WebSocket connection ID or an MQTT client ID
// for Evict, and a WebSocket connection ID or an MQTT subscribed topic for Send.
type Transport interface {
	Send(target string, payload []byte) error
	Evict(target string, reason entity.CloseReason, detail string)
}
