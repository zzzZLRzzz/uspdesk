package entity

import "time"

// HistoryEntry is one controller-initiated USP request and its outcome.
type HistoryEntry struct {
	ID           string    `json:"id"`
	DeviceID     string    `json:"device_id"`
	Op           string    `json:"op"`
	MsgID        string    `json:"msg_id"`
	OK           bool      `json:"ok"`
	Status       string    `json:"status"`
	ErrorCode    uint32    `json:"error_code,omitempty"`
	ErrorMsg     string    `json:"error_msg,omitempty"`
	RequestJSON  string    `json:"request_json,omitempty"`
	ResponseJSON string    `json:"response_json,omitempty"`
	DurationMS   int64     `json:"duration_ms"`
	CreatedAt    time.Time `json:"created_at"`
}

// TraceEntry is one inbound or outbound USP Record captured for debugging.
type TraceEntry struct {
	ID          uint64    `json:"id"`
	Time        time.Time `json:"time"`
	Direction   string    `json:"direction"`
	ConnID      string    `json:"conn_id,omitempty"`
	DeviceID    string    `json:"device_id,omitempty"`
	FromID      string    `json:"from_id,omitempty"`
	ToID        string    `json:"to_id,omitempty"`
	RecordType  string    `json:"record_type"`
	MessageType string    `json:"message_type,omitempty"`
	Size        int       `json:"size"`
	ContentJSON string    `json:"content_json,omitempty"`
}
