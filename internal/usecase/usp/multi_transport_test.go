package usp_test

import (
	"encoding/json"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"uspdesk/internal/entity"
	"uspdesk/internal/repo/memory"
	"uspdesk/internal/transport"
	"uspdesk/internal/usecase/usp"
	"uspdesk/internal/usp/record"
)

func TestSameEndpointHasIndependentSessionsPerTransport(t *testing.T) {
	wsTransport := &fakeTransport{}
	mqttTransport := &fakeTransport{}
	registry := transport.NewRegistry()
	registry.Register(entity.TransportID{Type: entity.ConnTypeWS}, wsTransport)
	registry.Register(entity.TransportID{Type: entity.ConnTypeMQTT}, mqttTransport)
	svc := usp.New(testControllerID, usp.Options{
		Logger:     discardLogger(),
		Sessions:   memory.NewSessionStore(),
		History:    memory.NewHistoryStore(),
		Transports: registry,
	})

	wsConn := entity.ConnInfo{ID: "ws-conn-1", Type: entity.ConnTypeWS, RemoteAddr: "127.0.0.1:1001", SessionPolicy: entity.SessionPolicyReplace}
	svc.OnOpen(wsConn)
	wsRec := record.NewWebSocketConnect(testControllerID, testAgentID)
	wsRaw, _ := proto.Marshal(wsRec)
	svc.OnRecord(wsConn, wsRec, wsRaw)

	mqttConn := entity.ConnInfo{ID: "client-1", Type: entity.ConnTypeMQTT, RemoteAddr: "127.0.0.1:1002"}
	svc.OnOpen(mqttConn)
	mqttRec := record.NewMQTTConnect(testControllerID, testAgentID, "usp/agent/endpoint")
	mqttRaw, _ := proto.Marshal(mqttRec)
	svc.OnRecord(mqttConn, mqttRec, mqttRaw)

	devices := svc.ListDevices()
	if len(devices) != 2 {
		t.Fatalf("expected one session per transport, got %+v", devices)
	}
	seen := map[entity.ConnType]bool{}
	for _, d := range devices {
		if d.EndpointID != testAgentID || !d.LongConnStatus || !d.MTPConnStatus {
			t.Fatalf("unexpected device entry: %+v", d)
		}
		seen[d.ConnType] = true
	}
	if !seen[entity.ConnTypeWS] || !seen[entity.ConnTypeMQTT] {
		t.Fatalf("missing transport session: %+v", devices)
	}

	// Outbound WS target is the WS connection ID.
	if _, err := svc.SendRequest(t.Context(), entity.ConnTypeWS, testAgentID, "get", json.RawMessage(`{"param_paths":["Device."]}`), 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	wsSent, _ := wsTransport.snapshot()
	if len(wsSent) != 1 || wsSent[0].target != "ws-conn-1" {
		t.Fatalf("unexpected WS send targets: %+v", wsSent)
	}

	// Outbound MQTT target is the subscribed reply topic, not the WS conn ID.
	if _, err := svc.SendRequest(t.Context(), entity.ConnTypeMQTT, testAgentID, "get", json.RawMessage(`{"param_paths":["Device."]}`), 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	mqttSent, _ := mqttTransport.snapshot()
	if len(mqttSent) != 1 || mqttSent[0].target != "usp/agent/endpoint" {
		t.Fatalf("unexpected MQTT send targets: %+v", mqttSent)
	}

	// Closing the WS connection keeps the MQTT session online.
	svc.OnClose(wsConn, nil)
	devices = svc.ListDevices()
	if len(devices) != 2 {
		t.Fatalf("expected both session records after WS close, got %+v", devices)
	}
	for _, d := range devices {
		if d.ConnType == entity.ConnTypeWS && (d.LongConnStatus || d.MTPConnStatus) {
			t.Fatalf("ws session should be offline: %+v", d)
		}
		if d.ConnType == entity.ConnTypeMQTT && (!d.LongConnStatus || !d.MTPConnStatus) {
			t.Fatalf("mqtt session should remain online: %+v", d)
		}
	}
}
