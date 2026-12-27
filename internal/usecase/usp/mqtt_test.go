package usp_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"uspdesk/internal/entity"
	"uspdesk/internal/mockagent"
	"uspdesk/internal/repo/memory"
	"uspdesk/internal/transport"
	mqtttransport "uspdesk/internal/transport/mqtt"
	"uspdesk/internal/usecase/usp"
)

type mqttHarness struct {
	ctrl *usp.Service
	srv  *mqtttransport.Server
}

func newMQTTHarness(t *testing.T, policy string) (*mqttHarness, context.Context) {
	t.Helper()
	log := discardLogger()
	registry := transport.NewRegistry()
	ctrl := usp.New(testControllerID, usp.Options{
		Logger:     log,
		Sessions:   memory.NewSessionStore(),
		History:    memory.NewHistoryStore(),
		Transports: registry,
	})
	srv, err := mqtttransport.New(mqtttransport.Config{
		Listen:        "127.0.0.1:0",
		KeepAlive:     30 * time.Second,
		SessionPolicy: entity.SessionPolicy(policy),
	}, ctrl, log)
	if err != nil {
		t.Fatalf("mqtt transport: %v", err)
	}
	registry.Register(entity.TransportID{Type: entity.ConnTypeMQTT}, srv)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		_ = srv.Close()
	})
	return &mqttHarness{ctrl: ctrl, srv: srv}, ctx
}

func startMQTTMockAgent(t *testing.T, h *mqttHarness, ctx context.Context, clientID, endpointID string) {
	t.Helper()
	agent := mockagent.NewMQTT(mockagent.MQTTConfig{
		BrokerURL:       h.srv.BrokerURL(),
		ClientID:        clientID,
		ControllerTopic: h.srv.ControllerTopic(),
		AgentTopic:      mqtttransport.AgentTopic(endpointID),
		ControllerID:    testControllerID,
		EndpointID:      endpointID,
		Logger:          discardLogger(),
		ReconnectDelay:  100 * time.Millisecond,
	})
	agent.Start(ctx)
	waitFor(t, 5*time.Second, "mqtt mock agent online", func() bool {
		for _, d := range h.ctrl.ListDevices() {
			if d.EndpointID == endpointID && d.ConnType == entity.ConnTypeMQTT && d.LongConnStatus && d.MTPConnStatus {
				return true
			}
		}
		return false
	})
}

func TestMQTTNoSessionGetWithMockAgent(t *testing.T) {
	h, ctx := newMQTTHarness(t, "replace")
	startMQTTMockAgent(t, h, ctx, testAgentID, testAgentID)

	devices := h.ctrl.ListDevices()
	if len(devices) != 1 || devices[0].ConnType != entity.ConnTypeMQTT || devices[0].Version != "1.5" {
		t.Fatalf("unexpected devices: %+v", devices)
	}

	entry, err := h.ctrl.SendRequest(ctx, entity.ConnTypeMQTT, testAgentID, "get",
		json.RawMessage(`{"param_paths":["Device.DeviceInfo."],"max_depth":0}`), 3*time.Second)
	if err != nil {
		t.Fatalf("SendRequest: %v", err)
	}
	if !entry.OK || entry.Status != "ok" || !strings.Contains(entry.ResponseJSON, "MockCorp") {
		t.Fatalf("unexpected mqtt response: %+v", entry)
	}

	foundConnect, foundGet := false, false
	for _, te := range h.ctrl.Trace(50) {
		if te.RecordType == "mqtt_connect" {
			foundConnect = true
		}
		if te.RecordType == "no_session_context" && te.ContentJSON != "" && strings.Contains(te.ContentJSON, "Device.DeviceInfo.") {
			foundGet = true
		}
	}
	if !foundConnect || !foundGet {
		t.Fatalf("trace missing mqtt records: connect=%v get=%v", foundConnect, foundGet)
	}
}
