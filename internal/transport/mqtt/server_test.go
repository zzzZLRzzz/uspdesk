package mqtt

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/packets"
	"github.com/eclipse/paho.golang/paho"
	"google.golang.org/protobuf/proto"

	"uspdesk/internal/transport"
	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

type testHandler struct {
	mu      sync.Mutex
	opened  []transport.ConnInfo
	closed  []transport.ConnInfo
	records chan *pb.Record
}

func newTestHandler() *testHandler {
	return &testHandler{records: make(chan *pb.Record, 16)}
}

func (h *testHandler) OnOpen(conn transport.ConnInfo) {
	h.mu.Lock()
	h.opened = append(h.opened, conn)
	h.mu.Unlock()
}

func (h *testHandler) OnRecord(_ transport.ConnInfo, rec *pb.Record, _ []byte) {
	h.records <- rec
}

func (h *testHandler) OnClose(conn transport.ConnInfo, _ error) {
	h.mu.Lock()
	h.closed = append(h.closed, conn)
	h.mu.Unlock()
}

func (h *testHandler) closedIDs() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, 0, len(h.closed))
	for _, c := range h.closed {
		out = append(out, c.ID)
	}
	return out
}

func waitFor(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestDisconnectReportsClose(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := newTestHandler()
	srv, err := New(Config{Listen: "127.0.0.1:0", KeepAlive: 2 * time.Second}, h, log)
	if err != nil {
		t.Fatalf("start server: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	up := make(chan struct{}, 1)
	brokerURL, err := url.Parse(srv.BrokerURL())
	if err != nil {
		t.Fatalf("parse broker url: %v", err)
	}
	cm, err := autopaho.NewConnection(ctx, autopaho.ClientConfig{
		ServerUrls:                    []*url.URL{brokerURL},
		KeepAlive:                     1,
		CleanStartOnInitialConnection: true,
		ConnectTimeout:                3 * time.Second,
		OnConnectionUp: func(*autopaho.ConnectionManager, *paho.Connack) {
			select {
			case up <- struct{}{}:
			default:
			}
		},
		ClientConfig: paho.ClientConfig{ClientID: "agent-test"},
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	select {
	case <-up:
	case <-time.After(3 * time.Second):
		t.Fatal("client did not connect")
	}
	subCtx, subCancel := context.WithTimeout(ctx, 3*time.Second)
	if _, err := cm.Subscribe(subCtx, &paho.Subscribe{Subscriptions: []paho.SubscribeOptions{{Topic: AgentTopic("agent-test"), QoS: 0}}}); err != nil {
		subCancel()
		t.Fatalf("subscribe: %v", err)
	}
	subCancel()
	rec := record.NewMQTTConnect("controller", "agent-test", AgentTopic("agent-test"))
	payload, _ := proto.Marshal(rec)
	pubCtx, pubCancel := context.WithTimeout(ctx, 3*time.Second)
	if _, err := cm.Publish(pubCtx, &paho.Publish{QoS: 0, Topic: ControllerTopic(), Payload: payload}); err != nil {
		pubCancel()
		t.Fatalf("publish: %v", err)
	}
	pubCancel()
	select {
	case <-h.records:
	case <-time.After(3 * time.Second):
		t.Fatal("record not received")
	}

	discCtx, discCancel := context.WithTimeout(context.Background(), 2*time.Second)
	if err := cm.Disconnect(discCtx); err != nil {
		t.Logf("disconnect: %v", err)
	}
	discCancel()
	waitFor(t, "OnClose after graceful DISCONNECT", 4*time.Second, func() bool {
		for _, id := range h.closedIDs() {
			if id == "agent-test" {
				return true
			}
		}
		return false
	})
}

func TestKeepAliveDetectsSilentClient(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := newTestHandler()
	srv, err := New(Config{Listen: "127.0.0.1:0", KeepAlive: 2 * time.Second}, h, log)
	if err != nil {
		t.Fatalf("start server: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	conn, err := net.Dial("tcp", srv.Addr())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close() }()
	clientID := "silent-agent"
	cp := packets.NewControlPacket(packets.CONNECT)
	connect := cp.Content.(*packets.Connect)
	connect.CleanStart = true
	connect.KeepAlive = 0 // must be overridden by Server Keep Alive
	connect.ClientID = clientID
	if _, err := cp.WriteTo(conn); err != nil {
		t.Fatalf("write connect: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := packets.ReadPacket(conn); err != nil {
		t.Fatalf("read connack: %v", err)
	}
	_ = conn.SetReadDeadline(time.Time{})
	start := time.Now()
	waitFor(t, "OnClose after keepalive timeout", 5*time.Second, func() bool {
		for _, id := range h.closedIDs() {
			if id == clientID {
				return true
			}
		}
		return false
	})
	t.Logf("keepalive close detected after %s", time.Since(start))
}
