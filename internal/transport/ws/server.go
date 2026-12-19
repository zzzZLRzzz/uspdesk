package ws

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"uspdesk/internal/transport"
)

const subprotocolV1USP = "v1.usp"

// Config holds the WebSocket transport settings.
type Config struct {
	Path         string
	PingInterval time.Duration
	PongTimeout  time.Duration
}

type Server struct {
	path         string
	handler      transport.Handler
	log          *slog.Logger
	pingInterval time.Duration
	pongWait     time.Duration
	nextID       atomic.Uint64
}

// New creates a WebSocket transport server. It implements http.Handler and
// reports decoded USP Records to a transport.Handler.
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
	return &Server{
		path:         cfg.Path,
		handler:      handler,
		log:          log,
		pingInterval: cfg.PingInterval,
		pongWait:     cfg.PongTimeout,
	}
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
	s.log.Debug("websocket opened", "conn", c.id, "remote", c.remoteAddr)
	if s.handler != nil {
		s.handler.OnOpen(c)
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
