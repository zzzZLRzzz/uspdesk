package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoadOrCreateAndEdit(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	ws := cfg.Server.Transports.WS
	if !cfg.MockAgent.Enabled || !ws.Enabled || ws.Listen != "0.0.0.0:8090" || ws.Path != "/usp" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	mqtt := cfg.Server.Transports.MQTT
	if !mqtt.Enabled || mqtt.Listen != "0.0.0.0:1883" || mqtt.KeepAliveSeconds != 30 {
		t.Fatalf("unexpected mqtt defaults: %+v", mqtt)
	}
	if cfg.Log.Level != "info" || cfg.Log.MaxSizeMB != 20 || cfg.Log.MaxBackups != 5 || cfg.Log.MaxAgeDays != 30 || !cfg.Log.Compress {
		t.Fatalf("unexpected log defaults: %+v", cfg.Log)
	}
	raw, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{
		"transports:", "ws:", "wss:", "mqtt:", "single_session_policy: replace", "mock_agent:",
		"max_size_mb: 20", "max_backups: 5", "max_age_days: 30", "compress: true",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("config file missing %q:\n%s", want, text)
		}
	}

	edited := strings.Replace(text, "listen: 127.0.0.1:0", "listen: 127.0.0.1:18080", 1)
	edited = strings.Replace(edited, "listen: 0.0.0.0:8090", "listen: 0.0.0.0:18090", 1)
	// Disable only the mock agent, leaving the ws transport enabled.
	idx := strings.Index(edited, "mock_agent:")
	if idx < 0 {
		t.Fatalf("config missing mock_agent section:\n%s", edited)
	}
	edited = edited[:idx] + strings.Replace(edited[idx:], "enabled: true", "enabled: false", 1)
	if err := os.WriteFile(Path(dir), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if cfg.MockAgent.Enabled {
		t.Fatal("mock_agent.enabled=false was not applied")
	}
	if cfg.Server.UI.Listen != "127.0.0.1:18080" {
		t.Fatalf("ui listen override lost: %q", cfg.Server.UI.Listen)
	}
	if cfg.Server.Transports.WS.Listen != "0.0.0.0:18090" {
		t.Fatalf("ws listen override lost: %q", cfg.Server.Transports.WS.Listen)
	}
	if cfg.Server.Transports.WS.Path != "/usp" {
		t.Fatalf("unspecified fields should keep defaults, got ws path %q", cfg.Server.Transports.WS.Path)
	}
}

func TestInvalidConfigRejected(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"ws path without slash", "server:\n  transports:\n    ws:\n      path: usp\n"},
		{"bad ws listen", "server:\n  transports:\n    ws:\n      listen: not-an-address\n"},
		{"port out of range", "server:\n  transports:\n    ws:\n      listen: 0.0.0.0:70000\n"},
		{"wss reserved", "server:\n  transports:\n    wss:\n      enabled: true\n"},
		{"bad mqtt listen", "server:\n  transports:\n    mqtt:\n      listen: not-an-address\n"},
		{"non-positive mqtt keepalive", "server:\n  transports:\n    mqtt:\n      keepalive_seconds: 0\n"},
		{"integrity reserved", "protocol:\n  integrity: true\n"},
		{"mock requires transport", "server:\n  transports:\n    ws:\n      enabled: false\n    mqtt:\n      enabled: false\n"},
		{"zero log max size", "log:\n  max_size_mb: 0\n"},
		{"negative log backups", "log:\n  max_backups: -1\n"},
		{"negative log age", "log:\n  max_age_days: -1\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(Path(dir), []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadOrCreate(dir); err == nil {
				t.Fatalf("expected invalid config to be rejected: %s", tc.body)
			}
		})
	}

	cfg := Default()
	cfg.Server.Transports.WS.SingleSessionPolicy = "whatever"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid single_session_policy to be rejected")
	}
	cfg = Default()
	cfg.Server.Transports.WS.PingIntervalSeconds = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected non-positive ping interval to be rejected")
	}
}

func TestLogRotationDefaultsForConfigWithoutRotationFields(t *testing.T) {
	dir := t.TempDir()
	body := "log:\n  level: debug\n"
	if err := os.WriteFile(Path(dir), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if cfg.Log.Level != "debug" || cfg.Log.MaxSizeMB != 20 || cfg.Log.MaxBackups != 5 || cfg.Log.MaxAgeDays != 30 || !cfg.Log.Compress {
		t.Fatalf("missing rotation fields should keep defaults: %+v", cfg.Log)
	}
}
