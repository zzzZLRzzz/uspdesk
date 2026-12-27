package usp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"uspdesk/internal/entity"
	"uspdesk/internal/repo/memory"
	"uspdesk/internal/transport"
	"uspdesk/internal/usecase/usp"
	"uspdesk/internal/usp/msg"
	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

func newVersionTestService(log *slog.Logger) (*usp.Service, *transport.Registry) {
	registry := transport.NewRegistry()
	svc := usp.New(testControllerID, usp.Options{
		Logger:     log,
		Sessions:   memory.NewSessionStore(),
		History:    memory.NewHistoryStore(),
		Transports: registry,
	})
	return svc, registry
}

type captureTransport struct {
	sent chan []byte
}

func (t *captureTransport) Send(_ string, payload []byte) error {
	t.sent <- append([]byte(nil), payload...)
	return nil
}

func (t *captureTransport) Evict(string, entity.CloseReason, string) {}

func connectPeer(t *testing.T, ctrl *usp.Service, registry *transport.Registry, peerID, version string) (entity.ConnInfo, *captureTransport) {
	t.Helper()
	cap := &captureTransport{sent: make(chan []byte, 8)}
	registry.Register(entity.TransportID{Type: entity.ConnTypeWS}, cap)
	conn := entity.ConnInfo{ID: "conn-1", Type: entity.ConnTypeWS, RemoteAddr: "127.0.0.1:1234"}
	ctrl.OnOpen(conn)
	rec := record.NewWebSocketConnect(testControllerID, peerID)
	rec.Version = version
	raw, err := proto.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	ctrl.OnRecord(conn, rec, raw)
	return conn, cap
}

type requestResult struct {
	entry *entity.HistoryEntry
	err   error
}

func startGetRequest(ctrl *usp.Service, peerID, args string, timeout time.Duration) <-chan requestResult {
	done := make(chan requestResult, 1)
	go func() {
		e, err := ctrl.SendRequest(context.Background(), entity.ConnTypeWS, peerID, "get", json.RawMessage(args), timeout)
		done <- requestResult{e, err}
	}()
	return done
}

func replyWithGetResp(t *testing.T, ctrl *usp.Service, conn entity.ConnInfo, peerID, version string, req *pb.Msg) {
	t.Helper()
	respMsg := &pb.Msg{
		Header: &pb.Header{MsgId: req.GetHeader().GetMsgId(), MsgType: pb.Header_GET_RESP},
		Body: &pb.Body{MsgBody: &pb.Body_Response{Response: &pb.Response{
			RespType: &pb.Response_GetResp{GetResp: &pb.GetResp{}},
		}}},
	}
	payload, err := proto.Marshal(respMsg)
	if err != nil {
		t.Fatal(err)
	}
	respRec := record.NewNoSession(testControllerID, peerID, payload)
	respRec.Version = version
	respRaw, err := proto.Marshal(respRec)
	if err != nil {
		t.Fatal(err)
	}
	ctrl.OnRecord(conn, respRec, respRaw)
}

func TestAgentVersionAdaptation(t *testing.T) {
	const peerID = "self::legacy-agent-1"
	ctrl, registry := newVersionTestService(discardLogger())
	conn, cap := connectPeer(t, ctrl, registry, peerID, "1.0")

	devices := ctrl.ListDevices()
	if len(devices) != 1 || devices[0].Version != "1.0" {
		t.Fatalf("device version not captured: %+v", devices)
	}

	done := startGetRequest(ctrl, peerID, `{"param_paths":["Device."]}`, 2*time.Second)
	var raw []byte
	select {
	case raw = <-cap.sent:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for outbound record")
	}
	out := &pb.Record{}
	if err := proto.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
	if out.Version != "1.0" {
		t.Fatalf("outbound record version = %q, want 1.0", out.Version)
	}
	req := &pb.Msg{}
	if err := proto.Unmarshal(out.GetNoSessionContext().GetPayload(), req); err != nil {
		t.Fatal(err)
	}
	get := req.GetBody().GetRequest().GetGet()
	if get == nil || get.GetMaxDepth() != 0 {
		t.Fatalf("unexpected get request: %+v", get)
	}
	replyWithGetResp(t, ctrl, conn, peerID, "1.2", req)
	if devices := ctrl.ListDevices(); len(devices) != 1 || devices[0].Version != "1.2" {
		t.Fatalf("device version not updated from inbound record: %+v", devices)
	}

	select {
	case r := <-done:
		if r.err != nil || r.entry == nil || !r.entry.OK {
			t.Fatalf("SendRequest result entry=%+v err=%v", r.entry, r.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SendRequest result")
	}
}

func TestVersionGatedFieldsRejectedForOlderAgent(t *testing.T) {
	const peerID = "self::legacy-agent-2"
	ctrl, registry := newVersionTestService(discardLogger())
	connectPeer(t, ctrl, registry, peerID, "1.0")

	cases := []struct {
		op   string
		args string
		want string
	}{
		{"get", `{"param_paths":["Device."],"max_depth":2}`, "max_depth"},
		{"get_supported_dm", `{"obj_paths":["Device."],"return_unique_key_sets":true}`, "return_unique_key_sets"},
	}
	for _, tc := range cases {
		_, err := ctrl.SendRequest(context.Background(), entity.ConnTypeWS, peerID, tc.op, json.RawMessage(tc.args), time.Second)
		var reqErr *entity.RequestError
		if !errors.As(err, &reqErr) || reqErr.Status != 400 || !strings.Contains(reqErr.Message, tc.want) {
			t.Errorf("%s: err = %v, want 400 mentioning %q", tc.op, err, tc.want)
		}
	}
}

func TestAgentVersionFallbackWarns(t *testing.T) {
	const peerID = "self::future-agent-1"
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	ctrl, registry := newVersionTestService(logger)
	_, cap := connectPeer(t, ctrl, registry, peerID, "2.0")

	_ = startGetRequest(ctrl, peerID, `{"param_paths":["Device."]}`, 150*time.Millisecond)
	raw := <-cap.sent
	out := &pb.Record{}
	if err := proto.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
	if out.Version != record.DefaultVersion {
		t.Fatalf("outbound record version = %q, want fallback %q", out.Version, record.DefaultVersion)
	}
	if !strings.Contains(logBuf.String(), "falling back to default record version") {
		t.Fatalf("expected fallback warning in logs: %q", logBuf.String())
	}
}

func TestControllerAdvertisesAllSupportedVersions(t *testing.T) {
	m, _, err := msg.BuildRequest("get_supported_protocol", json.RawMessage(`{}`), "m1", "1.0")
	if err != nil {
		t.Fatal(err)
	}
	got := m.GetBody().GetRequest().GetGetSupportedProtocol().GetControllerSupportedProtocolVersions()
	if got != record.SupportedVersions {
		t.Fatalf("controller_supported_protocol_versions = %q, want %q", got, record.SupportedVersions)
	}
}
