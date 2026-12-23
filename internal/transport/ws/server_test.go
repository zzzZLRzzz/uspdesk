package ws

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"uspdesk/internal/transport"
	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

type recordEvent struct {
	conn transport.ConnInfo
	rec  *pb.Record
	raw  []byte
}

type testHandler struct {
	opened  chan transport.ConnInfo
	records chan recordEvent
	closed  chan transport.ConnInfo
}

func (h *testHandler) OnOpen(c transport.ConnInfo) {
	select {
	case h.opened <- c:
	default:
	}
}

func (h *testHandler) OnRecord(c transport.ConnInfo, rec *pb.Record, raw []byte) {
	h.records <- recordEvent{conn: c, rec: rec, raw: raw}
}

func (h *testHandler) OnClose(c transport.ConnInfo, _ error) {
	select {
	case h.closed <- c:
	default:
	}
}

func newTestServerWithConfig(t *testing.T, cfg Config) (*httptest.Server, *testHandler) {
	t.Helper()
	h := &testHandler{
		opened:  make(chan transport.ConnInfo, 8),
		records: make(chan recordEvent, 16),
		closed:  make(chan transport.ConnInfo, 8),
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := New(cfg, h, log)
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return ts, h
}

func newTestServer(t *testing.T) (*httptest.Server, *testHandler) {
	return newTestServerWithConfig(t, Config{Path: "/usp", PingInterval: 2 * time.Second, PongTimeout: 2 * time.Second})
}

func dial(t *testing.T, ts *httptest.Server, protocols []string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/usp"
	return websocket.Dial(ctx, wsURL, &websocket.DialOptions{Subprotocols: protocols})
}

func waitEvent[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		var zero T
		return zero
	}
}

func writeBinary(t *testing.T, conn *websocket.Conn, data []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageBinary, data); err != nil {
		t.Fatalf("write record: %v", err)
	}
}

func TestHandshakeRequiresV1USPSubprotocol(t *testing.T) {
	ts, h := newTestServer(t)

	rejected := []struct {
		name      string
		protocols []string
	}{
		{"missing", nil},
		{"other protocol", []string{"v2.usp"}},
		{"wrong case", []string{"V1.USP"}},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			conn, resp, err := dial(t, ts, tc.protocols)
			if err == nil {
				_ = conn.CloseNow()
				t.Fatal("handshake without exact v1.usp must fail")
			}
			if resp == nil || resp.StatusCode != http.StatusBadRequest {
				status := 0
				if resp != nil {
					status = resp.StatusCode
				}
				t.Fatalf("expected HTTP 400, got status=%d err=%v", status, err)
			}
		})
	}

	conn, resp, err := dial(t, ts, []string{"v1.usp"})
	if err != nil {
		t.Fatalf("handshake with v1.usp failed: %v (resp=%v)", err, resp)
	}
	defer func() { _ = conn.CloseNow() }()
	if conn.Subprotocol() != "v1.usp" {
		t.Fatalf("negotiated subprotocol = %q", conn.Subprotocol())
	}
	waitEvent(t, h.opened, "OnOpen")

	rec := record.NewWebSocketConnect("uuid::11111111-1111-4111-8111-111111111111", "self::agent-1")
	data, err := proto.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	writeBinary(t, conn, data)
	ev := waitEvent(t, h.records, "OnRecord")
	if ev.rec.FromId != "self::agent-1" || ev.rec.ToId != "uuid::11111111-1111-4111-8111-111111111111" {
		t.Fatalf("unexpected record: %+v", ev.rec)
	}
	if !bytes.Equal(ev.raw, data) {
		t.Fatalf("raw bytes altered")
	}
	if _, ok := ev.rec.RecordType.(*pb.Record_WebsocketConnect); !ok {
		t.Fatalf("record type = %T", ev.rec.RecordType)
	}
}

func TestServerEchoesPingPayloadInPong(t *testing.T) {
	ts, h := newTestServer(t)
	conn, _, err := dial(t, ts, []string{"v1.usp"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()
	waitEvent(t, h.opened, "OnOpen")

	// Ping only completes when a concurrent Reader processes a pong that
	// carries the exact payload we sent.
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			if _, _, err := conn.Read(context.Background()); err != nil {
				return
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := conn.Ping(ctx); err != nil {
		t.Fatalf("ping failed, pong payload not echoed: %v", err)
	}
	_ = conn.CloseNow()
	waitEvent(t, readDone, "client read loop exit")
}

func TestServerPingsKeepConnectionAlive(t *testing.T) {
	ts, h := newTestServerWithConfig(t, Config{
		Path:         "/usp",
		PingInterval: 40 * time.Millisecond,
		PongTimeout:  300 * time.Millisecond,
	})
	conn, _, err := dial(t, ts, []string{"v1.usp"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()
	waitEvent(t, h.opened, "OnOpen")

	// A coder/websocket client answers server pings while it is reading.
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			if _, _, err := conn.Read(context.Background()); err != nil {
				return
			}
		}
	}()

	// Several ping/pong rounds must not close the connection.
	time.Sleep(250 * time.Millisecond)
	select {
	case <-h.closed:
		t.Fatal("connection closed even though the client answered pings")
	default:
	}

	rec := record.NewNoSession("uuid::11111111-1111-4111-8111-111111111111", "self::agent-1", []byte("still-alive"))
	data, err := proto.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	writeBinary(t, conn, data)
	ev := waitEvent(t, h.records, "OnRecord")
	if bytes.Equal(ev.raw, nil) || len(ev.raw) == 0 {
		t.Fatal("expected a record after ping/pong rounds")
	}
	_ = conn.CloseNow()
	waitEvent(t, readDone, "client read loop exit")
}

func TestServerClosesWhenPongTimesOut(t *testing.T) {
	ts, h := newTestServerWithConfig(t, Config{
		Path:         "/usp",
		PingInterval: 30 * time.Millisecond,
		PongTimeout:  120 * time.Millisecond,
	})
	conn, _, err := dial(t, ts, []string{"v1.usp"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()
	waitEvent(t, h.opened, "OnOpen")

	// Never read from the client conn, so it never answers the server ping.
	start := time.Now()
	waitEvent(t, h.closed, "OnClose after pong timeout")
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("pong timeout took too long: %v", elapsed)
	}
}

func TestClose1003OnInvalidFrames(t *testing.T) {
	cases := []struct {
		name    string
		msgType websocket.MessageType
		data    func() []byte
	}{
		{"text frame", websocket.MessageText, func() []byte { return []byte(`{"hello":"usp"}`) }},
		{"invalid protobuf", websocket.MessageBinary, func() []byte { return []byte{0xff, 0xff, 0xff, 0xff} }},
		{"empty binary frame", websocket.MessageBinary, func() []byte { return []byte{} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts, h := newTestServer(t)
			conn, _, err := dial(t, ts, []string{"v1.usp"})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.CloseNow() }()
			waitEvent(t, h.opened, "OnOpen")
			writeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			err = conn.Write(writeCtx, tc.msgType, tc.data())
			cancel()
			if err != nil {
				t.Fatalf("write: %v", err)
			}
			readCtx, readCancel := context.WithTimeout(context.Background(), 3*time.Second)
			_, _, err = conn.Read(readCtx)
			readCancel()
			if websocket.CloseStatus(err) != websocket.StatusUnsupportedData {
				t.Fatalf("expected close 1003, got %v", err)
			}
			waitEvent(t, h.closed, "OnClose")
		})
	}
}

func TestLargeFragmentedBinaryRecordReassembled(t *testing.T) {
	ts, h := newTestServer(t)
	conn, _, err := dial(t, ts, []string{"v1.usp"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()
	waitEvent(t, h.opened, "OnOpen")

	payload := bytes.Repeat([]byte("uspdesk-fragment-"), 3000)
	rec := record.NewNoSession("uuid::11111111-1111-4111-8111-111111111111", "self::agent-1", payload)
	data, err := proto.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	writeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	w, err := conn.Writer(writeCtx, websocket.MessageBinary)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	for off := 0; off < len(data); off += 700 {
		end := off + 700
		if end > len(data) {
			end = len(data)
		}
		if _, err := w.Write(data[off:end]); err != nil {
			cancel()
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		cancel()
		t.Fatal(err)
	}
	cancel()
	ev := waitEvent(t, h.records, "OnRecord")
	if !bytes.Equal(ev.raw, data) {
		t.Fatalf("reassembled record length = %d, want %d", len(ev.raw), len(data))
	}
	ns, ok := ev.rec.RecordType.(*pb.Record_NoSessionContext)
	if !ok || !bytes.Equal(ns.NoSessionContext.Payload, payload) {
		t.Fatalf("payload was not reassembled intact")
	}
}
