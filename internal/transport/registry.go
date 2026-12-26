package transport

import (
	"errors"
	"sync"

	"uspdesk/internal/entity"
)

// ErrNotRegistered is returned when a transport family has no registered
// outbound implementation.
var ErrNotRegistered = errors.New("transport not registered")

// Registry routes outbound sends and evictions to the transport adapter for
// each connection type. It implements the USP use case's outbound port.
type Registry struct {
	mu         sync.RWMutex
	transports map[entity.ConnType]Transport
}

// NewRegistry returns an empty transport registry.
func NewRegistry() *Registry {
	return &Registry{transports: make(map[entity.ConnType]Transport)}
}

// Register binds connType to its transport adapter.
func (r *Registry) Register(connType entity.ConnType, t Transport) {
	r.mu.Lock()
	r.transports[connType] = t
	r.mu.Unlock()
}

// Send publishes payload over the transport for connType.
func (r *Registry) Send(connType entity.ConnType, target string, payload []byte) error {
	r.mu.RLock()
	t := r.transports[connType]
	r.mu.RUnlock()
	if t == nil {
		return ErrNotRegistered
	}
	return t.Send(target, payload)
}

// Evict closes the transport connection or session identified by target.
func (r *Registry) Evict(connType entity.ConnType, target string, reason entity.CloseReason, detail string) {
	r.mu.RLock()
	t := r.transports[connType]
	r.mu.RUnlock()
	if t != nil {
		t.Evict(target, reason, detail)
	}
}
