package usp_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"uspdesk/internal/entity"
	"uspdesk/internal/mockagent"
	"uspdesk/internal/repo/memory"
	"uspdesk/internal/transport"
	"uspdesk/internal/transport/ws"
	"uspdesk/internal/usecase/usp"
	"uspdesk/internal/usp/pb"
	"uspdesk/internal/usp/record"
)

const (
	testControllerID = "uuid::11111111-1111-4111-8111-111111111111"
	testAgentID      = "self::mock-cpe-001"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

type harness struct {
	ctrl  *usp.Service
	ts    *httptest.Server
	wsURL string
}

func newHarness(t *testing.T) (*harness, context.Context) {
	return newHarnessWithPolicy(t, "replace")
}

func newHarnessWithPolicy(t *testing.T, policy string) (*harness, context.Context) {
	t.Helper()
	log := discardLogger()
	registry := transport.NewRegistry()
	ctrl := usp.New(testControllerID, usp.Options{
		Logger:     log,
		Sessions:   memory.NewSessionStore(),
		History:    memory.NewHistoryStore(),
		Transports: registry,
	})
	wsSrv := ws.New(ws.Config{
		Path:          "/usp",
		PingInterval:  5 * time.Second,
		PongTimeout:   15 * time.Second,
		SessionPolicy: entity.SessionPolicy(policy),
	}, ctrl, log)
	registry.Register(entity.TransportID{Type: entity.ConnTypeWS}, wsSrv)
	ts := httptest.NewServer(wsSrv)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	t.Cleanup(ts.Close)
	return &harness{ctrl: ctrl, ts: ts, wsURL: "ws" + strings.TrimPrefix(ts.URL, "http") + "/usp"}, ctx
}

func startMockAgent(t *testing.T, h *harness, ctx context.Context) *mockagent.Agent {
	t.Helper()
	agent := mockagent.New(mockagent.Options{
		URL:            h.wsURL,
		ControllerID:   testControllerID,
		EndpointID:     testAgentID,
		Logger:         discardLogger(),
		ReconnectDelay: 100 * time.Millisecond,
	})
	agent.Start(ctx)
	waitFor(t, 3*time.Second, "mock agent online", func() bool {
		ds := h.ctrl.ListDevices()
		return len(ds) == 1 && ds[0].LongConnStatus && ds[0].MTPConnStatus
	})
	return agent
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func dialWS(t *testing.T, wsURL string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{Subprotocols: []string{"v1.usp"}})
	if err != nil {
		t.Fatalf("dial %s: %v", wsURL, err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

func writeRecord(t *testing.T, conn *websocket.Conn, rec *pb.Record) {
	t.Helper()
	data, err := proto.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageBinary, data); err != nil {
		t.Fatalf("write record: %v", err)
	}
}

func send(t *testing.T, ctx context.Context, h *harness, op, args string) *entity.HistoryEntry {
	t.Helper()
	entry, err := h.ctrl.SendRequest(ctx, entity.ConnTypeWS, testAgentID, op, json.RawMessage(args), 2*time.Second)
	if err != nil {
		t.Fatalf("%s: SendRequest error: %v", op, err)
	}
	if entry == nil {
		t.Fatalf("%s: nil entry", op)
	}
	return entry
}

func mustContain(t *testing.T, entry *entity.HistoryEntry, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(entry.ResponseJSON, part) {
			t.Fatalf("%s response missing %q:\n%s", entry.Op, part, entry.ResponseJSON)
		}
	}
}

func TestNoSessionOperationsWithMockAgent(t *testing.T) {
	h, ctx := newHarness(t)
	startMockAgent(t, h, ctx)

	// Device metadata
	devices := h.ctrl.ListDevices()
	if len(devices) != 1 || devices[0].EndpointID != testAgentID || devices[0].ConnType != entity.ConnTypeWS || devices[0].Version != "1.5" {
		t.Fatalf("unexpected devices: %+v", devices)
	}
	if devices[0].SessionMode != "no_session_context" {
		t.Fatalf("session mode = %q", devices[0].SessionMode)
	}

	// Get parameter + object
	e := send(t, ctx, h, "get", `{"param_paths":["Device.DeviceInfo.Manufacturer","Device.Unknown.Param"],"max_depth":0}`)
	if !e.OK || e.Status != "ok" {
		t.Fatalf("get failed: %+v", e)
	}
	mustContain(t, e, "MockCorp", "7026")
	if e.RequestJSON == "" || e.ResponseJSON == "" {
		t.Fatal("history entry should include decoded request and response JSON")
	}

	e = send(t, ctx, h, "get", `{"param_paths":["Device.WiFi.Radio.1.Enable"]}`)
	mustContain(t, e, `"Enable": "true"`, `"resolved_path": "Device.WiFi.Radio.1."`)

	e = send(t, ctx, h, "get", `{"param_paths":["Device.DeviceInfo."],"max_depth":0}`)
	mustContain(t, e, "USP-MOCK-1000", "MOCK0001")

	e = send(t, ctx, h, "get", `{"param_paths":["Device.WiFi.Radio.*.Channel"]}`)
	mustContain(t, e, `"Channel": "36"`, `"Channel": "6"`, `"resolved_path": "Device.WiFi.Radio.1."`, `"resolved_path": "Device.WiFi.Radio.2."`)

	// GetSupportedDM
	e = send(t, ctx, h, "get_supported_dm", `{"obj_paths":["Device."],"first_level_only":false,"return_commands":true,"return_events":true,"return_params":true,"return_unique_key_sets":true}`)
	if !e.OK {
		t.Fatalf("get_supported_dm failed: %+v", e)
	}
	mustContain(t, e, "Device.WiFi.Radio.", "GetStatistics()", "ChannelChange!", "is_multi_instance", "unique_key_sets")

	// GetInstances
	e = send(t, ctx, h, "get_instances", `{"obj_paths":["Device.WiFi.Radio."],"first_level_only":false}`)
	mustContain(t, e, "Device.WiFi.Radio.1.", "Device.WiFi.Radio.2.")
	e = send(t, ctx, h, "get_instances", `{"obj_paths":["Device.DeviceInfo."]}`)
	mustContain(t, e, "7018")

	// GetSupportedProtocol
	e = send(t, ctx, h, "get_supported_protocol", `{}`)
	mustContain(t, e, `"agent_supported_protocol_versions": "1.5"`)

	// Set valid value then confirm
	e = send(t, ctx, h, "set", `{"allow_partial":false,"update_objs":[{"obj_path":"Device.WiFi.Radio.1.","param_settings":[{"param":"Channel","value":"149","required":false}]}]}`)
	if !e.OK {
		t.Fatalf("set failed: %+v", e)
	}
	mustContain(t, e, `"Channel": "149"`, `"affected_path": "Device.WiFi.Radio.1."`)
	e = send(t, ctx, h, "get", `{"param_paths":["Device.WiFi.Radio.1.Channel"]}`)
	mustContain(t, e, `"Channel": "149"`)

	// Set read-only parameter as required -> top-level Error 7021, value unchanged
	e = send(t, ctx, h, "set", `{"allow_partial":false,"update_objs":[{"obj_path":"Device.WiFi.Radio.1.","param_settings":[{"param":"OperatingFrequencyBand","value":"2.4GHz","required":true}]}]}`)
	if e.OK || e.Status != "error" || e.ErrorCode != 7021 {
		t.Fatalf("expected top-level 7021, got %+v", e)
	}
	mustContain(t, e, `"err_code": 7021`, "7013")
	e = send(t, ctx, h, "get", `{"param_paths":["Device.WiFi.Radio.1.OperatingFrequencyBand"]}`)
	mustContain(t, e, `"OperatingFrequencyBand": "5GHz"`)

	// Optional failure with allow_partial=false still returns SetResp with param_errs
	e = send(t, ctx, h, "set", `{"allow_partial":false,"update_objs":[{"obj_path":"Device.WiFi.Radio.1.","param_settings":[{"param":"Channel","value":"999","required":false}]}]}`)
	if !e.OK {
		t.Fatalf("optional failure should not fail the whole Set: %+v", e)
	}
	mustContain(t, e, "7012")

	// Add SSID.3, verify via GetInstances, mutate, then Delete idempotently
	e = send(t, ctx, h, "add", `{"allow_partial":false,"create_objs":[{"obj_path":"Device.WiFi.SSID.","param_settings":[{"param":"Name","value":"IoT","required":true},{"param":"SSID","value":"Mock-IoT","required":false},{"param":"Enable","value":"true","required":false}]}]}`)
	if !e.OK {
		t.Fatalf("add failed: %+v", e)
	}
	mustContain(t, e, `"instantiated_path": "Device.WiFi.SSID.3."`, `"Name": "IoT"`)
	e = send(t, ctx, h, "get_instances", `{"obj_paths":["Device.WiFi.SSID."]}`)
	mustContain(t, e, "Device.WiFi.SSID.3.")
	e = send(t, ctx, h, "get", `{"param_paths":["Device.WiFi.SSID.3.SSID"]}`)
	mustContain(t, e, `"SSID": "Mock-IoT"`)

	e = send(t, ctx, h, "delete", `{"allow_partial":false,"obj_paths":["Device.WiFi.SSID.3."]}`)
	if !e.OK {
		t.Fatalf("delete failed: %+v", e)
	}
	mustContain(t, e, `"affected_paths": [`, `Device.WiFi.SSID.3.`)
	e = send(t, ctx, h, "get_instances", `{"obj_paths":["Device.WiFi.SSID."]}`)
	if strings.Contains(e.ResponseJSON, "Device.WiFi.SSID.3.") {
		t.Fatalf("SSID.3 still present after delete:\n%s", e.ResponseJSON)
	}
	// Deleting an absent instance is an idempotent success with empty affected_paths.
	e = send(t, ctx, h, "delete", `{"allow_partial":false,"obj_paths":["Device.WiFi.SSID.3."]}`)
	if !e.OK {
		t.Fatalf("second delete should still be operation success: %+v", e)
	}
	if strings.Contains(e.ResponseJSON, `"affected_paths"`) {
		t.Fatalf("second delete should not report affected paths:\n%s", e.ResponseJSON)
	}

	// Operate success + command failure inside OperateResp
	e = send(t, ctx, h, "operate", `{"command":"Device.WiFi.Radio.1.GetStatistics()","command_key":"k1","send_resp":true,"input_args":{}}`)
	if !e.OK {
		t.Fatalf("operate failed: %+v", e)
	}
	mustContain(t, e, "BytesSent", "BytesReceived", `"executed_command": "Device.WiFi.Radio.1.GetStatistics()"`)
	e = send(t, ctx, h, "operate", `{"command":"Device.WiFi.Radio.1.Nope()","command_key":"k2","send_resp":true}`)
	if !e.OK {
		t.Fatalf("operate response with cmd_failure is still an OperateResp: %+v", e)
	}
	mustContain(t, e, "cmd_failure", "7022")

	// History is kept newest-first and capped.
	hist := h.ctrl.History(5)
	if len(hist) != 5 {
		t.Fatalf("history length = %d, want 5", len(hist))
	}
	if hist[0].Op != "operate" {
		t.Fatalf("newest history entry = %q, want operate", hist[0].Op)
	}

	// Trace entries carry decoded JSON content for the expandable detail view.
	trace := h.ctrl.Trace(20)
	foundContent := false
	for _, te := range trace {
		if te.ContentJSON != "" && strings.Contains(te.ContentJSON, "GetStatistics") {
			foundContent = true
			break
		}
	}
	if !foundContent {
		t.Fatalf("trace entries missing decoded JSON content: %+v", trace)
	}
}

func TestRequestTimeoutAndSelfEndpointID(t *testing.T) {
	h, ctx := newHarness(t)

	// A peer whose from_id equals the controller endpoint id must be rejected and must not register a device.
	selfConn := dialWS(t, h.wsURL)
	writeRecord(t, selfConn, record.NewWebSocketConnect(testControllerID, testControllerID))
	readCtx, readCancel := context.WithTimeout(context.Background(), 2*time.Second)
	_, _, err := selfConn.Read(readCtx)
	readCancel()
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("expected close 1008 for self endpoint id, got %v", err)
	}
	_ = selfConn.CloseNow()
	if ds := h.ctrl.ListDevices(); len(ds) != 0 {
		t.Fatalf("self endpoint should not be registered: %+v", ds)
	}

	// Silent agent: connects, receives request, never responds -> timeout entry.
	const silentID = "self::silent-agent-1"
	conn := dialWS(t, h.wsURL)
	writeRecord(t, conn, record.NewWebSocketConnect(testControllerID, silentID))
	waitFor(t, 2*time.Second, "silent agent online", func() bool {
		for _, d := range h.ctrl.ListDevices() {
			if d.EndpointID == silentID && d.LongConnStatus && d.MTPConnStatus {
				return true
			}
		}
		return false
	})

	start := time.Now()
	entry, err := h.ctrl.SendRequest(ctx, entity.ConnTypeWS, silentID, "get", json.RawMessage(`{"param_paths":["Device.DeviceInfo."]}`), 150*time.Millisecond)
	if err != nil {
		t.Fatalf("SendRequest: %v", err)
	}
	if entry.OK || entry.Status != "timeout" {
		t.Fatalf("expected timeout entry, got %+v", entry)
	}
	if entry.ErrorCode != 0 || !strings.Contains(entry.ErrorMsg, "timed out") {
		t.Fatalf("unexpected timeout message: %+v", entry)
	}
	if time.Since(start) < 100*time.Millisecond {
		t.Fatalf("timed out too early: %v", time.Since(start))
	}
	// The peer did receive the request record; verify drain then confirm no forged response stored.
	recvCtx, recvCancel := context.WithTimeout(context.Background(), time.Second)
	mt, data, err := conn.Read(recvCtx)
	recvCancel()
	if err != nil {
		t.Fatalf("silent peer should have received request record: %v", err)
	}
	if mt != websocket.MessageBinary {
		t.Fatalf("request record frame type = %v, want binary", mt)
	}
	var got pb.Record
	if err := proto.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal inbound record: %v", err)
	}
	if got.ToId != silentID || got.FromId != testControllerID {
		t.Fatalf("unexpected request record ids: to=%s from=%s", got.ToId, got.FromId)
	}
	if entry.ResponseJSON != "" {
		t.Fatalf("timeout entry must not contain a forged response: %+v", entry)
	}
}

func TestLongConnAndMTPConnStatus(t *testing.T) {
	h, _ := newHarness(t)
	const agentID = "self::status-agent"

	conn := dialWS(t, h.wsURL)
	writeRecord(t, conn, record.NewWebSocketConnect(testControllerID, agentID))
	waitFor(t, 2*time.Second, "agent connected", func() bool {
		for _, d := range h.ctrl.ListDevices() {
			if d.EndpointID == agentID && d.LongConnStatus && d.MTPConnStatus {
				return true
			}
		}
		return false
	})

	// Records addressed elsewhere are still captured in the trace with their
	// full envelope metadata.
	writeRecord(t, conn, record.NewNoSession("self::someone-else", agentID, []byte{1}))
	waitFor(t, 2*time.Second, "ignored record traced", func() bool {
		for _, te := range h.ctrl.Trace(10) {
			if te.Direction == "in" && te.ToID == "self::someone-else" && te.FromID == agentID &&
				te.ConnID != "" && te.ContentJSON != "" {
				return true
			}
		}
		return false
	})

	// A Disconnect record clears MTP status while the WebSocket stays open.
	writeRecord(t, conn, record.NewDisconnect(testControllerID, agentID, "bye", 0))
	waitFor(t, 2*time.Second, "mtp disconnected", func() bool {
		for _, d := range h.ctrl.ListDevices() {
			if d.EndpointID == agentID && d.LongConnStatus && !d.MTPConnStatus {
				return true
			}
		}
		return false
	})

	// Closing the WebSocket clears the long connection status too.
	if err := conn.Close(websocket.StatusNormalClosure, "done"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "long conn closed", func() bool {
		for _, d := range h.ctrl.ListDevices() {
			if d.EndpointID == agentID && !d.LongConnStatus && !d.MTPConnStatus {
				return true
			}
		}
		return false
	})
}

func TestSingleSessionPolicyWithEIDIndex(t *testing.T) {
	t.Run("replace", func(t *testing.T) {
		h, _ := newHarnessWithPolicy(t, "replace")
		const agentID = "self::policy-agent"

		oldConn := dialWS(t, h.wsURL)
		writeRecord(t, oldConn, record.NewWebSocketConnect(testControllerID, agentID))
		waitFor(t, 2*time.Second, "first connection online", func() bool {
			for _, d := range h.ctrl.ListDevices() {
				return d.EndpointID == agentID && d.MTPConnStatus
			}
			return false
		})

		newConn := dialWS(t, h.wsURL)
		writeRecord(t, newConn, record.NewWebSocketConnect(testControllerID, agentID))
		readCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, _, err := oldConn.Read(readCtx)
		cancel()
		if websocket.CloseStatus(err) != websocket.StatusNormalClosure {
			t.Fatalf("old connection should be closed with 1000, got %v", err)
		}
		waitFor(t, 2*time.Second, "new connection online", func() bool {
			for _, d := range h.ctrl.ListDevices() {
				return d.EndpointID == agentID && d.MTPConnStatus
			}
			return false
		})
		_ = newConn.Close(websocket.StatusNormalClosure, "")
		waitFor(t, 2*time.Second, "device offline after new close", func() bool {
			for _, d := range h.ctrl.ListDevices() {
				return d.EndpointID == agentID && !d.LongConnStatus && !d.MTPConnStatus
			}
			return false
		})
	})

	t.Run("reject", func(t *testing.T) {
		h, _ := newHarnessWithPolicy(t, "reject")
		const agentID = "self::reject-agent"

		first := dialWS(t, h.wsURL)
		writeRecord(t, first, record.NewWebSocketConnect(testControllerID, agentID))
		waitFor(t, 2*time.Second, "first connection online", func() bool {
			for _, d := range h.ctrl.ListDevices() {
				return d.EndpointID == agentID && d.MTPConnStatus
			}
			return false
		})

		second := dialWS(t, h.wsURL)
		writeRecord(t, second, record.NewWebSocketConnect(testControllerID, agentID))
		readCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, _, err := second.Read(readCtx)
		cancel()
		if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Fatalf("second connection should be closed with 1008, got %v", err)
		}
		for _, d := range h.ctrl.ListDevices() {
			if d.EndpointID == agentID && (!d.LongConnStatus || !d.MTPConnStatus) {
				t.Fatalf("first connection should remain online: %+v", d)
			}
		}
		_ = first.Close(websocket.StatusNormalClosure, "")
		waitFor(t, 2*time.Second, "device offline after first close", func() bool {
			for _, d := range h.ctrl.ListDevices() {
				return d.EndpointID == agentID && !d.LongConnStatus && !d.MTPConnStatus
			}
			return false
		})
	})
}
