// Package mqtt implements the built-in MQTT v5 transport. It runs an
// in-process MQTT 5 broker and connects a controller MQTT client to it for
// publishing Records back to Agents.
package mqtt

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
	broker "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"

	"uspdesk/internal/entity"
	"uspdesk/internal/transport"
)

const (
	// ContentType identifies a USP Record payload in MQTT 5 PUBLISH packets.
	ContentType = "usp.msg"

	// topicPrefix is the fixed prefix of all USP MQTT topics.
	topicPrefix = "usp"
	// controllerTopic is the fixed topic Agents publish Records to.
	controllerTopic = "usp/controller"

	publishQueueSize = 128
	publishTimeout   = 5 * time.Second

	// controllerClientID identifies the in-process controller client to the
	// embedded broker. It is internal and not configurable.
	controllerClientID = "uspdesk-controller"
)

var (
	ErrClosed        = errors.New("mqtt transport closed")
	ErrSendQueueFull = errors.New("mqtt send queue full")
)

// Config holds the embedded MQTT v5 broker settings.
type Config struct {
	Listen        string
	KeepAlive     time.Duration
	SessionPolicy entity.SessionPolicy
	// TLS enables MQTT over TLS on the broker listener (mqtts).
	TLS *tls.Config
	// ClientTLS is used by the in-process controller client to reach the
	// broker; required when TLS is set (loopback only).
	ClientTLS *tls.Config
}

// ControllerTopic is the fixed topic Agents publish Records to.
func ControllerTopic() string { return controllerTopic }

// AgentTopic is the default topic an Agent subscribes to for this endpoint.
func AgentTopic(endpointID string) string {
	return topicPrefix + "/" + endpointID + "/endpoint"
}

type publishRequest struct {
	topic   string
	payload []byte
}

// Server runs the embedded MQTT 5 broker, reports Agent events to a
// transport.Handler and implements transport.Transport for the controller.
type Server struct {
	log             *slog.Logger
	handler         transport.Handler
	controllerTopic string

	ctx              context.Context
	cancel           context.CancelFunc
	broker           *broker.Server
	ln               net.Listener
	secure           bool
	cm               *autopaho.ConnectionManager
	keepAliveSeconds uint16
	sessionPolicy    entity.SessionPolicy

	publishCh chan publishRequest
	closed    atomic.Bool
	closeOnce sync.Once
}

var _ transport.Transport = (*Server)(nil)

// New starts the embedded MQTT 5 broker and the controller MQTT client.
func New(cfg Config, handler transport.Handler, log *slog.Logger) (*Server, error) {
	if log == nil {
		log = slog.Default()
	}
	if cfg.Listen == "" {
		cfg.Listen = "0.0.0.0:1883"
	}
	if cfg.KeepAlive <= 0 {
		cfg.KeepAlive = 30 * time.Second
	}
	if cfg.SessionPolicy == "" {
		cfg.SessionPolicy = entity.SessionPolicyReplace
	}
	keepAliveSeconds := uint16(cfg.KeepAlive / time.Second)
	if keepAliveSeconds == 0 {
		keepAliveSeconds = 30
	}

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return nil, fmt.Errorf("listen on mqtt broker address %s: %w", cfg.Listen, err)
	}
	secure := cfg.TLS != nil
	if secure {
		ln = tls.NewListener(ln, cfg.TLS)
	}
	if secure && cfg.ClientTLS == nil {
		cfg.ClientTLS = &tls.Config{InsecureSkipVerify: true, MinVersion: cfg.TLS.MinVersion} //nolint:gosec // loopback-only internal client
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		log:              log,
		handler:          handler,
		controllerTopic:  ControllerTopic(),
		ctx:              ctx,
		cancel:           cancel,
		ln:               ln,
		secure:           secure,
		publishCh:        make(chan publishRequest, publishQueueSize),
		keepAliveSeconds: keepAliveSeconds,
		sessionPolicy:    cfg.SessionPolicy,
	}

	caps := broker.NewDefaultServerCapabilities()
	caps.MinimumProtocolVersion = 5
	b := broker.New(&broker.Options{Capabilities: caps, Logger: log})
	// The embedded broker is a local loopback-style debug transport, so allow
	// all clients and topics; reachability is controlled by the listen address.
	if err := b.AddHook(new(auth.AllowHook), nil); err != nil {
		cancel()
		_ = ln.Close()
		return nil, fmt.Errorf("register mqtt auth hook: %w", err)
	}
	if err := b.AddHook(&brokerHook{server: s, current: make(map[string]*broker.Client)}, nil); err != nil {
		cancel()
		_ = ln.Close()
		return nil, fmt.Errorf("register mqtt broker hook: %w", err)
	}
	if err := b.AddListener(listeners.NewNet("tcp", ln)); err != nil {
		cancel()
		_ = b.Close()
		return nil, fmt.Errorf("register mqtt broker listener: %w", err)
	}
	s.broker = b
	go func() {
		if err := b.Serve(); err != nil {
			log.Warn("mqtt broker stopped", "err", err)
		}
	}()

	scheme := "mqtt"
	if secure {
		scheme = "mqtts"
	}
	brokerURL, err := url.Parse(scheme + "://" + dialAddress(ln.Addr().String()))
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	cm, err := autopaho.NewConnection(ctx, autopaho.ClientConfig{
		ServerUrls:                    []*url.URL{brokerURL},
		KeepAlive:                     keepAliveSeconds,
		CleanStartOnInitialConnection: true,
		SessionExpiryInterval:         0,
		ConnectTimeout:                publishTimeout,
		ReconnectBackoff:              autopaho.NewConstantBackoff(500 * time.Millisecond),
		TlsCfg:                        cfg.ClientTLS,
		ClientConfig: paho.ClientConfig{
			ClientID: controllerClientID,
		},
	})
	if err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("create mqtt controller client: %w", err)
	}
	s.cm = cm
	awaitCtx, awaitCancel := context.WithTimeout(ctx, publishTimeout)
	defer awaitCancel()
	if err := cm.AwaitConnection(awaitCtx); err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("connect mqtt controller client: %w", err)
	}
	go s.publishLoop()
	return s, nil
}

// Addr returns the bound broker listener address.
func (s *Server) Addr() string { return s.ln.Addr().String() }

// BrokerURL returns the loopback broker URL (mqtt:// or mqtts://) for
// clients on this host.
func (s *Server) BrokerURL() string {
	scheme := "mqtt"
	if s.secure {
		scheme = "mqtts"
	}
	return scheme + "://" + dialAddress(s.ln.Addr().String())
}

// ControllerTopic returns the topic the controller receives Agent Records on.
func (s *Server) ControllerTopic() string { return s.controllerTopic }

// Send enqueues a Record payload for publishing to the given MQTT topic.
func (s *Server) Send(topic string, payload []byte) error {
	if s.closed.Load() {
		return ErrClosed
	}
	select {
	case s.publishCh <- publishRequest{topic: topic, payload: payload}:
		return nil
	default:
		return ErrSendQueueFull
	}
}

// Evict disconnects the MQTT client with the given client ID.
func (s *Server) Evict(clientID string, reason entity.CloseReason, detail string) {
	go func() {
		cl, ok := s.broker.Clients.Get(clientID)
		if !ok {
			return
		}
		code := packets.CodeSuccess
		if reason == entity.ClosePolicyViolation {
			code = packets.ErrAdministrativeAction
		}
		s.log.Info("evicting mqtt client", "client_id", clientID, "reason", detail)
		if err := s.broker.DisconnectClient(cl, code); err != nil {
			s.log.Debug("mqtt client eviction ended", "client_id", clientID, "err", err)
		}
	}()
}

// Close stops the controller client, the broker and the listener.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		if s.cm != nil {
			disconnectCtx, cancel := context.WithTimeout(context.Background(), publishTimeout)
			_ = s.cm.Disconnect(disconnectCtx)
			cancel()
		}
		s.cancel()
		if s.broker != nil {
			_ = s.broker.Close()
		}
		if s.ln != nil {
			_ = s.ln.Close()
		}
	})
	return nil
}

func (s *Server) publishLoop() {
	for {
		select {
		case <-s.ctx.Done():
			return
		case req := <-s.publishCh:
			pub := &paho.Publish{
				QoS:        0,
				Topic:      req.topic,
				Payload:    req.payload,
				Properties: &paho.PublishProperties{ContentType: ContentType},
			}
			ctx, cancel := context.WithTimeout(s.ctx, publishTimeout)
			_, err := s.cm.Publish(ctx, pub)
			cancel()
			if err != nil {
				s.log.Warn("mqtt publish failed", "topic", req.topic, "err", err)
			}
		}
	}
}

// dialAddress turns a wildcard listener address into a loopback address for
// the in-process controller client.
func dialAddress(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}
