package ws

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"uspdesk/internal/entity"
	"uspdesk/internal/transport"
)

const subprotocolV1USP = "v1.usp"

// Config holds the WebSocket transport settings.
type Config struct {
	Path          string
	PingInterval  time.Duration
	PongTimeout   time.Duration
	SessionPolicy entity.SessionPolicy
	Secure        bool // true for wss
}

type Server struct {
	path          string
	handler       transport.Handler
	log           *slog.Logger
	pingInterval  time.Duration
	pongWait      time.Duration
	sessionPolicy entity.SessionPolicy
	secure        bool
	nextID        atomic.Uint64

	mu    sync.Mutex
	conns map[string]*Conn
}

var _ transport.Transport = (*Server)(nil)

// New creates a WebSocket transport server. It implements http.Handler,
// reports events to a transport.Handler and sends records on behalf of the
// controller.
func New(cfg Config, handler transport.Handler, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	if cfg.Path == "" {
		cfg.Path = "/usp"
	}
	if cfg.PingInterval <= 0 {
		cfg.PingInterval = 20 * time.Second
	}
	if cfg.PongTimeout <= 0 {
		cfg.PongTimeout = 60 * time.Second
	}
	if cfg.SessionPolicy == "" {
		cfg.SessionPolicy = entity.SessionPolicyReplace
	}
	return &Server{
		path:          cfg.Path,
		handler:       handler,
		log:           log,
		pingInterval:  cfg.PingInterval,
		pongWait:      cfg.PongTimeout,
		sessionPolicy: cfg.SessionPolicy,
		secure:        cfg.Secure,
		conns:         make(map[string]*Conn),
	}
}

// Send enqueues a binary record for the WebSocket connection with the given
// connection ID.
func (s *Server) Send(connID string, payload []byte) error {
	s.mu.Lock()
	c := s.conns[connID]
	s.mu.Unlock()
	if c == nil {
		return ErrClosed
	}
	return c.sendBinary(payload)
}

// Evict closes the WebSocket connection with the given connection ID.
func (s *Server) Evict(connID string, reason entity.CloseReason, detail string) {
	s.mu.Lock()
	c := s.conns[connID]
	s.mu.Unlock()
	if c != nil {
		c.close(reason, detail)
	}
}

func (s *Server) addConn(c *Conn) {
	s.mu.Lock()
	s.conns[c.id] = c
	s.mu.Unlock()
}

func (s *Server) removeConn(connID string) {
	s.mu.Lock()
	delete(s.conns, connID)
	s.mu.Unlock()
}

// ServeHTTP implements the WebSocket endpoint handshake and upgrades compliant clients.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != s.path {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !hasSubprotocol(r, subprotocolV1USP) {
		s.log.Warn("rejecting websocket handshake: missing Sec-WebSocket-Protocol v1.usp", "remote", r.RemoteAddr)
		http.Error(w, "Sec-WebSocket-Protocol: v1.usp is required", http.StatusBadRequest)
		return
	}
	// The request must already offer v1.usp, so Accept will negotiate exactly
	// that configured subprotocol; no post-upgrade check is needed.
	raw, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols: []string{subprotocolV1USP},
		// USP Agents are standalone devices that do not carry browser
		// credentials. The v1.usp subprotocol is enforced before upgrading,
		// so cross-origin browser handshakes do not introduce CSRF risk here.
		InsecureSkipVerify: true,
	})
	if err != nil {
		s.log.Warn("websocket handshake failed", "remote", r.RemoteAddr, "err", err)
		return
	}
	id := fmt.Sprintf("ws-%d", s.nextID.Add(1))
	c := &Conn{
		id:         id,
		remoteAddr: r.RemoteAddr,
		ws:         raw,
		srv:        s,
		send:       make(chan []byte, sendQueueSize),
		done:       make(chan struct{}),
	}
	s.addConn(c)
	s.log.Debug("websocket opened", "conn", c.id, "remote", c.remoteAddr)
	if s.handler != nil {
		s.handler.OnOpen(c.info())
	}
	go c.writePump()
	go c.pingPump()
	go c.readPump()
}

// hasSubprotocol reports whether any Sec-WebSocket-Protocol header value
// offered by the client contains the wanted subprotocol token. WebSocket
// subprotocol identifiers are case-sensitive tokens (RFC 6455).
func hasSubprotocol(r *http.Request, want string) bool {
	for _, value := range r.Header.Values("Sec-WebSocket-Protocol") {
		for _, token := range strings.Split(value, ",") {
			if strings.TrimSpace(token) == want {
				return true
			}
		}
	}
	return false
}
