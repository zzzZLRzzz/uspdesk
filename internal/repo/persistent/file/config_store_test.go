package file

import (
	"os"
	"strings"
	"testing"

	"uspdesk/internal/config"
	"uspdesk/internal/entity"
)

func TestLoadOrCreateGeneratesControllerIDAndPersists(t *testing.T) {
	dir := t.TempDir()
	store := NewConfigStore(dir)
	cfg, err := store.LoadOrCreate()
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if !strings.HasPrefix(cfg.Controller.EndpointID, "uuid::") || entity.ValidateEndpointID(cfg.Controller.EndpointID) != nil {
		t.Fatalf("expected generated uuid controller id, got %q", cfg.Controller.EndpointID)
	}
	raw, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"controller:", "endpoint_id: " + cfg.Controller.EndpointID, "transports:", "ws:", "mqtt:"} {
		if !strings.Contains(text, want) {
			t.Fatalf("config.yaml missing %q:\n%s", want, text)
		}
	}

	// Reload returns the persisted ID instead of generating another one.
	again, err := store.LoadOrCreate()
	if err != nil || again.Controller.EndpointID != cfg.Controller.EndpointID {
		t.Fatalf("reload id=%q err=%v, want %q", again.Controller.EndpointID, err, cfg.Controller.EndpointID)
	}
}

func TestLoadOrCreateUsesConfiguredControllerID(t *testing.T) {
	dir := t.TempDir()
	body := "controller:\n  endpoint_id: self::my-controller\n"
	if err := os.WriteFile(Path(dir), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := NewConfigStore(dir).LoadOrCreate()
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if cfg.Controller.EndpointID != "self::my-controller" {
		t.Fatalf("configured controller id lost: %q", cfg.Controller.EndpointID)
	}
	if cfg.Server.Transports.WS.Listen != "0.0.0.0:8090" {
		t.Fatalf("unspecified defaults lost: %+v", cfg.Server.Transports.WS)
	}
}

func TestLoadOrCreateIgnoresEmptyControllerIDAndGenerates(t *testing.T) {
	dir := t.TempDir()
	body := "controller:\n  endpoint_id: \"\"\n"
	if err := os.WriteFile(Path(dir), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := NewConfigStore(dir).LoadOrCreate()
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if !strings.HasPrefix(cfg.Controller.EndpointID, "uuid::") {
		t.Fatalf("empty controller id should generate uuid, got %q", cfg.Controller.EndpointID)
	}
}

func TestLoadOrCreateRejectsInvalidConfigAndIdentity(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"invalid controller id", "controller:\n  endpoint_id: bad id\n"},
		{"invalid ws listen", "server:\n  transports:\n    ws:\n      listen: nope\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(Path(dir), []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := NewConfigStore(dir).LoadOrCreate(); err == nil {
				t.Fatalf("expected invalid config to be rejected")
			}
		})
	}
}

func TestSavePreservesConfig(t *testing.T) {
	dir := t.TempDir()
	store := NewConfigStore(dir)
	cfg := config.Default()
	cfg.Controller.EndpointID = "self::saved-controller"
	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := store.LoadOrCreate()
	if err != nil || loaded.Controller.EndpointID != "self::saved-controller" {
		t.Fatalf("reload: %+v err=%v", loaded, err)
	}
}
