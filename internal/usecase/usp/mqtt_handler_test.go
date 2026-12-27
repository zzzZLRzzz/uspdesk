package usp_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"uspdesk/internal/entity"
	"uspdesk/internal/repo/memory"
	"uspdesk/internal/transport"
	"uspdesk/internal/usecase/usp"
	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

type sendCall struct {
	target  string
	payload []byte
}

type evictCall struct {
	target string
	reason entity.CloseReason
	detail string
}

type fakeTransport struct {
	mu      sync.Mutex
	sent    []sendCall
	evicted []evictCall
}

func (f *fakeTransport) Send(target string, payload []byte) error {
	f.mu.Lock()
	f.sent = append(f.sent, sendCall{target: target, payload: append([]byte(nil), payload...)})
	f.mu.Unlock()
	return nil
}

func (f *fakeTransport) Evict(target string, reason entity.CloseReason, detail string) {
	f.mu.Lock()
	f.evicted = append(f.evicted, evictCall{target: target, reason: reason, detail: detail})
	f.mu.Unlock()
}

func (f *fakeTransport) snapshot() ([]sendCall, []evictCall) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sendCall(nil), f.sent...), append([]evictCall(nil), f.evicted...)
}

func mqttConn(id string) entity.ConnInfo {
	return mqttConnWithPolicy(id, entity.SessionPolicyReplace)
}

func mqttConnWithPolicy(id string, policy entity.SessionPolicy) entity.ConnInfo {
	return entity.ConnInfo{ID: id, Type: entity.ConnTypeMQTT, RemoteAddr: "127.0.0.1:12345", SessionPolicy: policy}
}

func newServiceWithTransport(ft transport.Transport) *usp.Service {
	registry := transport.NewRegistry()
	if ft != nil {
		registry.Register(entity.TransportID{Type: entity.ConnTypeMQTT}, ft)
	}
	return usp.New(testControllerID, usp.Options{
		Logger:     discardLogger(),
		Sessions:   memory.NewSessionStore(),
		History:    memory.NewHistoryStore(),
		Transports: registry,
	})
}

func connectMQTTWith(t *testing.T, ctrl *usp.Service, conn entity.ConnInfo, endpointID, replyTopic string) {
	t.Helper()
	ctrl.OnOpen(conn)
	rec := record.NewMQTTConnect(testControllerID, endpointID, replyTopic)
	raw, err := proto.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	ctrl.OnRecord(conn, rec, raw)
}

func connectMQTT(t *testing.T, ctrl *usp.Service, connID, endpointID, replyTopic string) {
	t.Helper()
	connectMQTTWith(t, ctrl, mqttConn(connID), endpointID, replyTopic)
}

func TestMQTTConnectReplaceAndOutboundTopic(t *testing.T) {
	ft := &fakeTransport{}
	ctrl := newServiceWithTransport(ft)

	connectMQTT(t, ctrl, "client-old", testAgentID, "usp/agent-old/endpoint")
	devices := ctrl.ListDevices()
	if len(devices) != 1 || devices[0].ConnType != entity.ConnTypeMQTT || !devices[0].LongConnStatus || !devices[0].MTPConnStatus {
		t.Fatalf("unexpected devices after connect: %+v", devices)
	}

	// Outbound records target the subscribed topic advertised in MQTTConnect.
	ctx := context.Background()
	entry, err := ctrl.SendRequest(ctx, entity.ConnTypeMQTT, testAgentID, "get", json.RawMessage(`{"param_paths":["Device."]}`), 50*time.Millisecond)
	if err != nil {
		t.Fatalf("SendRequest: %v", err)
	}
	if entry.Status != "timeout" {
		t.Fatalf("expected timeout entry, got %+v", entry)
	}
	sent, _ := ft.snapshot()
	if len(sent) != 1 || sent[0].target != "usp/agent-old/endpoint" {
		t.Fatalf("unexpected outbound send targets: %+v", sent)
	}
	var req pb.Record
	if err := proto.Unmarshal(sent[0].payload, &req); err != nil {
		t.Fatalf("unmarshal outbound record: %v", err)
	}
	if req.ToId != testAgentID || req.FromId != testControllerID {
		t.Fatalf("unexpected outbound record ids: %+v", &req)
	}

	// A second client claiming the same endpoint replaces the first in replace mode.
	connectMQTT(t, ctrl, "client-new", testAgentID, "usp/agent-new/endpoint")
	_, evicted := ft.snapshot()
	if len(evicted) != 1 || evicted[0].target != "client-old" || evicted[0].reason != entity.CloseNormal {
		t.Fatalf("unexpected evictions: %+v", evicted)
	}

	// A late OnClose for the replaced client must not clear the new session.
	ctrl.OnClose(mqttConn("client-old"), nil)
	devices = ctrl.ListDevices()
	if len(devices) != 1 || !devices[0].LongConnStatus || !devices[0].MTPConnStatus {
		t.Fatalf("stale close cleared current session: %+v", devices)
	}

	// The new reply topic is used for subsequent outbound records.
	_, _ = ctrl.SendRequest(ctx, entity.ConnTypeMQTT, testAgentID, "get", json.RawMessage(`{"param_paths":["Device."]}`), 20*time.Millisecond)
	sent, _ = ft.snapshot()
	if len(sent) != 2 || sent[1].target != "usp/agent-new/endpoint" {
		t.Fatalf("unexpected outbound targets after replace: %+v", sent)
	}

	// Closing the current client clears the long connection and MTP status.
	ctrl.OnClose(mqttConn("client-new"), nil)
	devices = ctrl.ListDevices()
	if len(devices) != 1 || devices[0].LongConnStatus || devices[0].MTPConnStatus {
		t.Fatalf("current close did not clear status: %+v", devices)
	}
}

func TestMQTTConnectRejectPolicy(t *testing.T) {
	ft := &fakeTransport{}
	ctrl := newServiceWithTransport(ft)

	rejectConn := func(id string) entity.ConnInfo {
		return mqttConnWithPolicy(id, entity.SessionPolicyReject)
	}
	connectMQTTWith(t, ctrl, rejectConn("client-first"), testAgentID, "usp/first/endpoint")
	connectMQTTWith(t, ctrl, rejectConn("client-second"), testAgentID, "usp/second/endpoint")

	_, evicted := ft.snapshot()
	if len(evicted) != 1 || evicted[0].target != "client-second" || evicted[0].reason != entity.ClosePolicyViolation {
		t.Fatalf("unexpected evictions: %+v", evicted)
	}
	// The rejected client's close must not affect the established session.
	ctrl.OnClose(mqttConn("client-second"), nil)
	devices := ctrl.ListDevices()
	if len(devices) != 1 || !devices[0].LongConnStatus || !devices[0].MTPConnStatus {
		t.Fatalf("reject policy did not keep first session: %+v", devices)
	}

	// Invalid reply topics are ignored and do not replace the session.
	badConn := rejectConn("client-bad")
	ctrl.OnOpen(badConn)
	rec := record.NewMQTTConnect(testControllerID, testAgentID, "usp/+/endpoint")
	raw, _ := proto.Marshal(rec)
	ctrl.OnRecord(badConn, rec, raw)
	devices = ctrl.ListDevices()
	if len(devices) != 1 || !devices[0].MTPConnStatus {
		t.Fatalf("wildcard reply topic changed session: %+v", devices)
	}
}

func TestOnRecordFromUnknownConnectionIgnored(t *testing.T) {
	ctrl := newServiceWithTransport(nil)
	rec := record.NewMQTTConnect(testControllerID, testAgentID, "usp/agent/endpoint")
	raw, _ := proto.Marshal(rec)
	// No OnOpen: the controller does not know this connection.
	ctrl.OnRecord(mqttConn("client-unknown"), rec, raw)
	if ds := ctrl.ListDevices(); len(ds) != 0 {
		t.Fatalf("unknown connection should be ignored: %+v", ds)
	}
}
