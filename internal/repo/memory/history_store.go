package memory

import (
	"sync"

	"uspdesk/internal/entity"
)

// HistoryStore keeps recent request history and record trace entries in
// fixed-capacity in-memory rings.
type HistoryStore struct {
	history *ring[entity.HistoryEntry]
	trace   *ring[entity.TraceEntry]
}

// NewHistoryStore returns an in-memory history/trace repository.
func NewHistoryStore() *HistoryStore {
	return &HistoryStore{
		history: newRing[entity.HistoryEntry](500),
		trace:   newRing[entity.TraceEntry](2000),
	}
}

// AddHistory appends a request history entry.
func (s *HistoryStore) AddHistory(e entity.HistoryEntry) {
	s.history.Add(e)
}

// ListHistory returns up to limit entries, newest first.
func (s *HistoryStore) ListHistory(limit int) []entity.HistoryEntry {
	return s.history.List(limit)
}

// AddTrace appends an inbound or outbound record trace entry.
func (s *HistoryStore) AddTrace(e entity.TraceEntry) {
	s.trace.Add(e)
}

// ListTrace returns up to limit trace entries, newest first.
func (s *HistoryStore) ListTrace(limit int) []entity.TraceEntry {
	return s.trace.List(limit)
}

// ring is a fixed-capacity in-memory circular buffer. It never blocks
// readers/writers long.
type ring[T any] struct {
	mu    sync.Mutex
	cap   int
	items []T
	next  int
	count int
}

func newRing[T any](capacity int) *ring[T] {
	if capacity <= 0 {
		capacity = 1
	}
	return &ring[T]{cap: capacity, items: make([]T, capacity)}
}

func (r *ring[T]) Add(v T) {
	r.mu.Lock()
	r.items[r.next] = v
	r.next = (r.next + 1) % r.cap
	if r.count < r.cap {
		r.count++
	}
	r.mu.Unlock()
}

// List returns up to limit items, newest first.
func (r *ring[T]) List(limit int) []T {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := r.count
	if limit > 0 && limit < n {
		n = limit
	}
	out := make([]T, 0, n)
	idx := r.next - 1
	if idx < 0 {
		idx += r.cap
	}
	for i := 0; i < n; i++ {
		out = append(out, r.items[idx])
		idx--
		if idx < 0 {
			idx += r.cap
		}
	}
	return out
}
