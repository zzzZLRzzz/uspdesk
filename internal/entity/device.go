package entity

import "time"

// Device is one endpoint/transport session shown in the UI device list. The
// same endpoint connected over WS and MQTT appears once per transport.
type Device struct {
	EndpointID     string      `json:"endpoint_id"`
	ConnType       ConnType    `json:"conn_type"`
	Secure         bool        `json:"secure"`
	LongConnStatus bool        `json:"long_conn_status"`
	MTPConnStatus  bool        `json:"mtp_conn_status"`
	RemoteAddr     string      `json:"remote_addr"`
	ConnectedAt    *time.Time  `json:"connected_at,omitempty"`
	SessionMode    SessionMode `json:"session_mode"`
	Version        string      `json:"version,omitempty"`
}
