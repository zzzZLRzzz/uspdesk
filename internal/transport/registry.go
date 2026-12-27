package transport

import (
	"errors"
	"sync"

	"uspdesk/internal/entity"
)

// ErrNotRegistered is returned when a concrete transport instance has no
// registered outbound implementation.
var ErrNotRegistered = errors.New("transport not registered")

// Registry routes outbound sends and evictions to the concrete transport
// server (plain or TLS) that owns a connection. It implements the USP use
// case's outbound port.
type Registry struct {
	mu         sync.RWMutex
	transports map[entity.TransportID]Transport
}

// NewRegistry returns an empty transport registry.
func NewRegistry() *Registry {
	return &Registry{transports: make(map[entity.TransportID]Transport)}
}

// Register binds a concrete transport instance (for example ws plain or wss)
// to its adapter.
func (r *Registry) Register(id entity.TransportID, t Transport) {
	r.mu.Lock()
	r.transports[id] = t
	r.mu.Unlock()
}

// Send publishes payload over the transport that owns ref.
func (r *Registry) Send(ref entity.ConnRef, target string, payload []byte) error {
	r.mu.RLock()
	t := r.transports[ref.TransportID()]
	r.mu.RUnlock()
	if t == nil {
		return ErrNotRegistered
	}
	return t.Send(target, payload)
}

// Evict closes the transport connection or session identified by ref/target.
func (r *Registry) Evict(ref entity.ConnRef, target string, reason entity.CloseReason, detail string) {
	r.mu.RLock()
	t := r.transports[ref.TransportID()]
	r.mu.RUnlock()
	if t != nil {
		t.Evict(target, reason, detail)
	}
}
