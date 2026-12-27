package mqtt

import (
	"sync"

	broker "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/packets"
	"google.golang.org/protobuf/proto"

	"uspdesk/internal/entity"
	"uspdesk/internal/usp/pb"
)

// brokerHook bridges the embedded MQTT 5 broker to the transport.Handler.
// It tracks the current broker client per client ID so stale disconnect events
// from a taken-over connection are ignored.
type brokerHook struct {
	broker.HookBase
	server  *Server
	mu      sync.Mutex
	current map[string]*broker.Client
}

func (h *brokerHook) ID() string { return "uspdesk-broker-hook" }

func (h *brokerHook) Provides(b byte) bool {
	return b == broker.OnConnect || b == broker.OnDisconnect || b == broker.OnPublished
}

func (h *brokerHook) OnConnect(cl *broker.Client, _ packets.Packet) error {
	if h.server.keepAliveSeconds > 0 {
		cl.State.Keepalive = h.server.keepAliveSeconds
		cl.State.ServerKeepalive = true
	}
	h.mu.Lock()
	h.current[cl.ID] = cl
	h.mu.Unlock()
	if h.server.handler != nil {
		h.server.handler.OnOpen(entity.ConnInfo{
			ID:            cl.ID,
			Type:          entity.ConnTypeMQTT,
			Secure:        h.server.secure,
			RemoteAddr:    cl.Net.Remote,
			SessionPolicy: h.server.sessionPolicy,
		})
	}
	return nil
}

func (h *brokerHook) OnDisconnect(cl *broker.Client, err error, _ bool) {
	h.mu.Lock()
	if h.current[cl.ID] != cl {
		h.mu.Unlock()
		return
	}
	delete(h.current, cl.ID)
	h.mu.Unlock()
	if h.server.handler != nil {
		h.server.handler.OnClose(entity.ConnInfo{
			ID:            cl.ID,
			Type:          entity.ConnTypeMQTT,
			Secure:        h.server.secure,
			RemoteAddr:    cl.Net.Remote,
			SessionPolicy: h.server.sessionPolicy,
		}, err)
	}
}

func (h *brokerHook) OnPublished(cl *broker.Client, pk packets.Packet) {
	if cl == nil {
		return
	}
	if pk.TopicName != h.server.controllerTopic {
		h.server.log.Debug("ignoring MQTT publish on non-controller topic", "topic", pk.TopicName, "client_id", cl.ID)
		return
	}
	h.mu.Lock()
	current := h.current[cl.ID] == cl
	h.mu.Unlock()
	if !current {
		return
	}
	rec := &pb.Record{}
	if err := proto.Unmarshal(pk.Payload, rec); err != nil {
		h.server.log.Warn("ignoring invalid USP Record published over MQTT", "client_id", cl.ID, "err", err)
		return
	}
	if h.server.handler != nil {
		h.server.handler.OnRecord(entity.ConnInfo{
			ID:            cl.ID,
			Type:          entity.ConnTypeMQTT,
			Secure:        h.server.secure,
			RemoteAddr:    cl.Net.Remote,
			SessionPolicy: h.server.sessionPolicy,
		}, rec, pk.Payload)
	}
}
