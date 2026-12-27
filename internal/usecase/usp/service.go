package usp

import (
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"uspdesk/internal/entity"
)

const (
	DefaultTimeout = 10 * time.Second
	MaxTimeout     = 2 * time.Minute
)

type Options struct {
	Logger     *slog.Logger
	Sessions   SessionStore
	History    HistoryStore
	Transports TransportGateway
}

// Service implements the USP Controller use case: MTP session lifecycle,
// inbound Record routing, controller-initiated requests, history and trace.
// Methods suffixed with Locked require s.mu to be held by the caller.
type Service struct {
	endpointID string
	log        *slog.Logger

	sessions   SessionStore
	history    HistoryStore
	transports TransportGateway

	mu sync.Mutex
	// pending holds every in-flight request. key: msg_id, value: *pendingCall
	pending map[string]*pendingCall

	traceSeq atomic.Uint64
	seq      atomic.Uint64
}

func New(endpointID string, opts Options) *Service {
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		endpointID: endpointID,
		log:        log,
		sessions:   opts.Sessions,
		history:    opts.History,
		transports: opts.Transports,
		pending:    make(map[string]*pendingCall),
	}
}

// nextMsgID returns a process-wide unique controller msg_id.
func (s *Service) nextMsgID() string {
	n := s.seq.Add(1)
	return fmt.Sprintf("c-%d-%d", time.Now().UnixMilli(), n)
}

func (s *Service) OnOpen(conn entity.ConnInfo) {
	s.mu.Lock()
	s.sessions.OpenConn(conn.Ref())
	s.mu.Unlock()
}

func (s *Service) OnClose(conn entity.ConnInfo, err error) {
	var deviceID string
	s.mu.Lock()
	deviceID, known := s.sessions.RemoveConn(conn.Ref())
	if known && deviceID != "" {
		key := entity.SessionKey{ConnType: conn.Type, EndpointID: deviceID}
		if st, ok := s.sessions.GetSession(key); ok && st.ConnID == conn.ID && st.Secure == conn.Secure {
			st.ConnID = ""
			st.Secure = false
			st.ReplyTopic = ""
			st.MTPConnStatus = false
			st.ConnectedAt = time.Time{}
			s.sessions.PutSession(key, st)
			s.failPendingLocked(conn.Type, deviceID, pendingResult{err: errConnectionClosed, status: "disconnected"})
		}
	}
	s.mu.Unlock()
	if known && deviceID != "" {
		s.log.Info("device disconnected", "device", deviceID, "conn_type", conn.Type, "err", err)
	}
}

// ListDevices returns one entry per (endpoint, transport) MTP state. The same
// endpoint connected over WS and MQTT therefore appears once per transport
// with independent LongConnStatus and MTPConnStatus values.
func (s *Service) ListDevices() []entity.Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]entity.Device, 0)
	appendStates := func(ct entity.ConnType) {
		for _, st := range s.sessions.ListSessions(ct) {
			dto := entity.Device{
				EndpointID:    st.EndpointID,
				ConnType:      ct,
				Secure:        st.Secure,
				MTPConnStatus: st.MTPConnStatus,
				RemoteAddr:    st.RemoteAddr,
				SessionMode:   st.SessionMode,
				Version:       st.USPVersion,
			}
			if st.MTPConnStatus && !st.ConnectedAt.IsZero() {
				t := st.ConnectedAt
				dto.ConnectedAt = &t
			}
			if st.ConnID != "" {
				ref := entity.ConnRef{Type: ct, Secure: st.Secure, ID: st.ConnID}
				if bound, known := s.sessions.ConnEndpoint(ref); known && bound == st.EndpointID {
					dto.LongConnStatus = true
				}
			}
			out = append(out, dto)
		}
	}
	appendStates(entity.ConnTypeWS)
	appendStates(entity.ConnTypeMQTT)
	sort.Slice(out, func(i, j int) bool {
		if out[i].MTPConnStatus != out[j].MTPConnStatus {
			return out[i].MTPConnStatus
		}
		if out[i].LongConnStatus != out[j].LongConnStatus {
			return out[i].LongConnStatus
		}
		if out[i].EndpointID != out[j].EndpointID {
			return out[i].EndpointID < out[j].EndpointID
		}
		return out[i].ConnType < out[j].ConnType
	})
	return out
}

func (s *Service) History(limit int) []entity.HistoryEntry {
	return s.history.ListHistory(limit)
}

func (s *Service) Trace(limit int) []entity.TraceEntry {
	return s.history.ListTrace(limit)
}

// otherMTPMapHas reports whether deviceID has a session on a transport other
// than ct.
func (s *Service) otherMTPMapHas(ct entity.ConnType, deviceID string) bool {
	for _, other := range []entity.ConnType{entity.ConnTypeWS, entity.ConnTypeMQTT} {
		if other == ct {
			continue
		}
		if _, ok := s.sessions.GetSession(entity.SessionKey{ConnType: other, EndpointID: deviceID}); ok {
			return true
		}
	}
	return false
}

func (s *Service) evict(ref entity.ConnRef, target string, reason entity.CloseReason, detail string) {
	if s.transports != nil {
		s.transports.Evict(ref, target, reason, detail)
	}
}
