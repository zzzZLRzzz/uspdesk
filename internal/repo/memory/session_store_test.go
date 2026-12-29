package memory

import (
	"testing"

	"uspdesk/internal/entity"
)

func TestSessionStoreSeparatesTransportSessions(t *testing.T) {
	s := NewSessionStore()
	wsConn := entity.ConnRef{Type: entity.ConnTypeWS, ID: "ws-1"}
	mqttConn := entity.ConnRef{Type: entity.ConnTypeMQTT, ID: "client-1"}
	s.OpenConn(wsConn)
	s.OpenConn(mqttConn)
	s.SetConnEndpoint(wsConn, "self::device")
	s.SetConnEndpoint(mqttConn, "self::device")
	s.PutSession(entity.SessionKey{ConnType: entity.ConnTypeWS, EndpointID: "self::device"}, entity.Session{EndpointID: "self::device", ConnID: "ws-1"})
	s.PutSession(entity.SessionKey{ConnType: entity.ConnTypeMQTT, EndpointID: "self::device"}, entity.Session{EndpointID: "self::device", ConnID: "client-1"})

	ws, ok := s.GetSession(entity.SessionKey{ConnType: entity.ConnTypeWS, EndpointID: "self::device"})
	if !ok || ws.ConnID != "ws-1" {
		t.Fatalf("unexpected ws session: %+v ok=%v", ws, ok)
	}
	mqtt, ok := s.GetSession(entity.SessionKey{ConnType: entity.ConnTypeMQTT, EndpointID: "self::device"})
	if !ok || mqtt.ConnID != "client-1" {
		t.Fatalf("unexpected mqtt session: %+v ok=%v", mqtt, ok)
	}
	if len(s.ListSessions(entity.ConnTypeWS)) != 1 || len(s.ListSessions(entity.ConnTypeMQTT)) != 1 {
		t.Fatalf("sessions not separated by transport")
	}
}

func TestHistoryStoreRingOrderAndLimit(t *testing.T) {
	s := NewHistoryStore()
	defer func() { _ = s.Close() }()
	for i := 0; i < 3; i++ {
		if err := s.PublishHistory(entity.HistoryEntry{ID: string(rune('a' + i))}); err != nil {
			t.Fatalf("PublishHistory: %v", err)
		}
	}
	got := s.ListHistory(2)
	if len(got) != 2 || got[0].ID != "c" || got[1].ID != "b" {
		t.Fatalf("unexpected history order: %+v", got)
	}
}
