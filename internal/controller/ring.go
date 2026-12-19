package controller

import "sync"

// ring is a fixed-capacity in-memory circular buffer. It never blocks readers/writers long.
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
