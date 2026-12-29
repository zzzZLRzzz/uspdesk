package memory

import "uspdesk/internal/entity"

const (
	historyCapacity  = 500
	historyQueueSize = 256
	traceCapacity    = 2000
	traceQueueSize   = 1024
)

// HistoryStore keeps recent request history and record trace entries in
// bounded in-memory streams backed by worker goroutines.
type HistoryStore struct {
	history *Stream[entity.HistoryEntry]
	trace   *Stream[entity.TraceEntry]
}

// NewHistoryStore returns an in-memory history/trace repository.
func NewHistoryStore() *HistoryStore {
	return &HistoryStore{
		history: NewStream[entity.HistoryEntry](historyCapacity, historyQueueSize),
		trace:   NewStream[entity.TraceEntry](traceCapacity, traceQueueSize),
	}
}

// PublishHistory enqueues a request history entry without blocking.
func (s *HistoryStore) PublishHistory(e entity.HistoryEntry) error {
	return s.history.Push(e)
}

// ListHistory returns up to limit entries, newest first.
func (s *HistoryStore) ListHistory(limit int) []entity.HistoryEntry {
	return s.history.Snapshot(limit)
}

// PublishTrace enqueues an inbound or outbound record trace entry without
// blocking.
func (s *HistoryStore) PublishTrace(e entity.TraceEntry) error {
	return s.trace.Push(e)
}

// ListTrace returns up to limit trace entries, newest first.
func (s *HistoryStore) ListTrace(limit int) []entity.TraceEntry {
	return s.trace.Snapshot(limit)
}

// Close drains and stops both worker goroutines.
func (s *HistoryStore) Close() error {
	_ = s.history.Close()
	_ = s.trace.Close()
	return nil
}
