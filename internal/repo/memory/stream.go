package memory

import (
	"errors"
	"sync"
)

var (
	// ErrQueueFull is returned by Push when the bounded queue is full.
	ErrQueueFull = errors.New("stream queue full")
	// ErrStreamClosed is returned when the stream is closing or closed.
	ErrStreamClosed = errors.New("stream closed")
)

const defaultQueueSize = 1024

// Stream is a fixed-capacity ring buffer owned by a single worker goroutine.
// Writers enqueue through a bounded queue and never block: Push returns
// ErrQueueFull when the queue is full. Snapshot flushes queued writes before
// copying the ring, so a Snapshot issued after a successful Push on the same
// goroutine always observes that entry.
type Stream[T any] struct {
	queue    chan T
	snapshot chan snapReq[T]
	quit     chan struct{}
	done     chan struct{}
	closed   sync.Once

	// The following fields are owned by the worker goroutine only.
	ring  []T
	next  int
	count int
}

type snapReq[T any] struct {
	limit int
	reply chan []T
}

// NewStream creates a stream retaining at most capacity entries and buffering
// up to queueSize pending writes. Non-positive values fall back to defaults.
func NewStream[T any](capacity, queueSize int) *Stream[T] {
	if capacity <= 0 {
		capacity = 1
	}
	if queueSize <= 0 {
		queueSize = defaultQueueSize
	}
	s := &Stream[T]{
		queue:    make(chan T, queueSize),
		snapshot: make(chan snapReq[T]),
		quit:     make(chan struct{}),
		done:     make(chan struct{}),
		ring:     make([]T, capacity),
	}
	go s.run()
	return s
}

// Push enqueues v without blocking. It returns ErrQueueFull when the queue is
// full and ErrStreamClosed when the stream is closing or closed.
func (s *Stream[T]) Push(v T) error {
	select {
	case <-s.quit:
		return ErrStreamClosed
	case s.queue <- v:
		select {
		case <-s.quit:
			return ErrStreamClosed
		default:
			return nil
		}
	default:
		return ErrQueueFull
	}
}

// Snapshot returns up to limit entries, newest first. A non-positive limit
// returns all retained entries. It returns nil once the stream is closed.
func (s *Stream[T]) Snapshot(limit int) []T {
	reply := make(chan []T, 1)
	select {
	case <-s.done:
		return nil
	case s.snapshot <- snapReq[T]{limit: limit, reply: reply}:
	}
	select {
	case out := <-reply:
		return out
	case <-s.done:
		return nil
	}
}

// Close stops accepting writes, drains already queued writes, and waits for
// the worker goroutine to exit. Close is idempotent.
func (s *Stream[T]) Close() error {
	s.closed.Do(func() { close(s.quit) })
	<-s.done
	return nil
}

func (s *Stream[T]) run() {
	defer close(s.done)
	for {
		select {
		case v := <-s.queue:
			s.apply(v)
		case req := <-s.snapshot:
			s.flushQueued()
			req.reply <- s.copyRing(req.limit)
		case <-s.quit:
			s.drain()
			return
		}
	}
}

// drain applies every queued write and answers pending snapshot requests
// before the worker exits.
func (s *Stream[T]) drain() {
	for {
		select {
		case v := <-s.queue:
			s.apply(v)
		case req := <-s.snapshot:
			s.flushQueued()
			req.reply <- s.copyRing(req.limit)
		default:
			return
		}
	}
}

// flushQueued applies writes that were already buffered when a snapshot
// request arrived, preserving read-your-write for the requesting goroutine.
func (s *Stream[T]) flushQueued() {
	for i := len(s.queue); i > 0; i-- {
		select {
		case v := <-s.queue:
			s.apply(v)
		default:
			return
		}
	}
}

func (s *Stream[T]) apply(v T) {
	s.ring[s.next] = v
	s.next = (s.next + 1) % len(s.ring)
	if s.count < len(s.ring) {
		s.count++
	}
}

func (s *Stream[T]) copyRing(limit int) []T {
	n := s.count
	if limit > 0 && limit < n {
		n = limit
	}
	out := make([]T, n)
	capacity := len(s.ring)
	for i := 0; i < n; i++ {
		idx := s.next - 1 - i
		if idx < 0 {
			idx += capacity
		}
		out[i] = s.ring[idx]
	}
	return out
}
