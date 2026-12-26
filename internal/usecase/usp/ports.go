package usp

import "uspdesk/internal/entity"

// SessionStore stores connection indexes and per-(transport, endpoint) MTP
// sessions. Implementations are provided by the repo layer.
type SessionStore interface {
	OpenConn(ref entity.ConnRef)
	RemoveConn(ref entity.ConnRef) (endpointID string, known bool)
	ConnEndpoint(ref entity.ConnRef) (endpointID string, known bool)
	SetConnEndpoint(ref entity.ConnRef, endpointID string)
	GetSession(key entity.SessionKey) (entity.Session, bool)
	PutSession(key entity.SessionKey, st entity.Session)
	ListSessions(connType entity.ConnType) []entity.Session
}

// HistoryStore stores recent request history and record trace entries.
type HistoryStore interface {
	AddHistory(e entity.HistoryEntry)
	ListHistory(limit int) []entity.HistoryEntry
	AddTrace(e entity.TraceEntry)
	ListTrace(limit int) []entity.TraceEntry
}

// TransportGateway is the outbound port of the USP use case. target is the
// transport-specific destination returned by Session.SendTarget for Send, and
// the connection ID/client ID for Evict.
type TransportGateway interface {
	Send(connType entity.ConnType, target string, payload []byte) error
	Evict(connType entity.ConnType, target string, reason entity.CloseReason, detail string)
}
