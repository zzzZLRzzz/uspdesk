package settings_test

import (
	"testing"

	"uspdesk/internal/config"
	"uspdesk/internal/repo/persistent/file"
	"uspdesk/internal/usecase/settings"
)

func TestUpdateSettingsAndIdentity(t *testing.T) {
	dir := t.TempDir()
	svc := settings.New(file.NewConfigStore(dir))

	ws, err := svc.UpdateWSTransport(config.WSTransportConfig{
		Enabled:             true,
		Listen:              "127.0.0.1:19090",
		Path:                "/usp2",
		PingIntervalSeconds: 25,
		PongTimeoutSeconds:  70,
		SingleSessionPolicy: "reject",
	})
	if err != nil || ws.Listen != "127.0.0.1:19090" {
		t.Fatalf("UpdateWSTransport: %+v err=%v", ws, err)
	}
	if _, err := svc.UpdateWSTransport(config.WSTransportConfig{Enabled: true, Listen: "bad", Path: "/usp", PingIntervalSeconds: 1, PongTimeoutSeconds: 1, SingleSessionPolicy: "replace"}); err == nil {
		t.Fatal("expected validation error")
	}
	if _, err := svc.UpdateMQTTTransport(config.MQTTTransportConfig{Enabled: true, Listen: "127.0.0.1:18830", KeepAliveSeconds: 45}); err != nil {
		t.Fatal(err)
	}
	if id, err := svc.UpdateIdentity("self::edited-controller"); err != nil || id != "self::edited-controller" {
		t.Fatalf("UpdateIdentity: %q err=%v", id, err)
	}
	if _, err := svc.UpdateIdentity("bad id"); err == nil {
		t.Fatal("invalid identity accepted")
	}
	got, err := svc.Identity()
	if err != nil || got != "self::edited-controller" {
		t.Fatalf("Identity = %q err=%v", got, err)
	}
}
