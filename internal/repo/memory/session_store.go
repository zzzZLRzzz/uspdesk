package memory

import (
	"sync"

	"uspdesk/internal/entity"
)

// SessionStore is an in-memory implementation of usecase session storage.
// Connection indexes map an open transport connection to its bound endpoint,
// while sessions are keyed by (transport, endpoint) because one endpoint can
// be connected independently over WS and MQTT.
type SessionStore struct {
	mu        sync.Mutex
	connIndex map[entity.ConnRef]string
	sessions  map[entity.SessionKey]entity.Session
}

// NewSessionStore returns an empty in-memory session store.
func NewSessionStore() *SessionStore {
	return &SessionStore{
		connIndex: make(map[entity.ConnRef]string),
		sessions:  make(map[entity.SessionKey]entity.Session),
	}
}

// OpenConn registers an open connection if it is not known yet.
func (s *SessionStore) OpenConn(ref entity.ConnRef) {
	s.mu.Lock()
	if _, exists := s.connIndex[ref]; !exists {
		s.connIndex[ref] = ""
	}
	s.mu.Unlock()
}

// ConnEndpoint returns the endpoint currently bound to ref.
func (s *SessionStore) ConnEndpoint(ref entity.ConnRef) (endpointID string, known bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	endpointID, known = s.connIndex[ref]
	return endpointID, known
}

// SetConnEndpoint binds an already-open connection to endpointID.
func (s *SessionStore) SetConnEndpoint(ref entity.ConnRef, endpointID string) {
	s.mu.Lock()
	if _, known := s.connIndex[ref]; known {
		s.connIndex[ref] = endpointID
	}
	s.mu.Unlock()
}

// RemoveConn removes a connection from the index and returns its previous
// endpoint binding.
func (s *SessionStore) RemoveConn(ref entity.ConnRef) (endpointID string, known bool) {
	s.mu.Lock()
	endpointID, known = s.connIndex[ref]
	delete(s.connIndex, ref)
	s.mu.Unlock()
	return endpointID, known
}

// GetSession returns the session for (transport, endpoint).
func (s *SessionStore) GetSession(key entity.SessionKey) (entity.Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.sessions[key]
	return st, ok
}

// PutSession stores the session for (transport, endpoint).
func (s *SessionStore) PutSession(key entity.SessionKey, st entity.Session) {
	s.mu.Lock()
	s.sessions[key] = st
	s.mu.Unlock()
}

// ListSessions returns all sessions for one transport type.
func (s *SessionStore) ListSessions(connType entity.ConnType) []entity.Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]entity.Session, 0)
	for key, st := range s.sessions {
		if key.ConnType == connType {
			out = append(out, st)
		}
	}
	return out
}
