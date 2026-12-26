package config

import "testing"

func TestDefaults(t *testing.T) {
	cfg := Default()
	if !cfg.MockAgent.Enabled || cfg.MockAgent.EndpointID != "self::mock-cpe-001" {
		t.Fatalf("unexpected mock defaults: %+v", cfg.MockAgent)
	}
	if cfg.Controller.EndpointID != "" {
		t.Fatalf("controller id should default empty for auto-generation, got %q", cfg.Controller.EndpointID)
	}
	ws := cfg.Server.Transports.WS
	if !ws.Enabled || ws.Listen != "0.0.0.0:8090" || ws.Path != "/usp" || ws.PingIntervalSeconds != 20 || ws.PongTimeoutSeconds != 60 || ws.SingleSessionPolicy != "replace" {
		t.Fatalf("unexpected ws defaults: %+v", ws)
	}
	mqtt := cfg.Server.Transports.MQTT
	if !mqtt.Enabled || mqtt.Listen != "0.0.0.0:1883" || mqtt.KeepAliveSeconds != 30 {
		t.Fatalf("unexpected mqtt defaults: %+v", mqtt)
	}
	if cfg.Log.Level != "info" || cfg.Log.MaxSizeMB != 20 || cfg.Log.MaxBackups != 5 || cfg.Log.MaxAgeDays != 30 || !cfg.Log.Compress {
		t.Fatalf("unexpected log defaults: %+v", cfg.Log)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config should be valid: %v", err)
	}
}

func TestInvalidConfigRejected(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"ws path without slash", func(c *Config) { c.Server.Transports.WS.Path = "usp" }},
		{"bad ws listen", func(c *Config) { c.Server.Transports.WS.Listen = "not-an-address" }},
		{"port out of range", func(c *Config) { c.Server.Transports.WS.Listen = "0.0.0.0:70000" }},
		{"bad ws policy", func(c *Config) { c.Server.Transports.WS.SingleSessionPolicy = "whatever" }},
		{"non-positive ping interval", func(c *Config) { c.Server.Transports.WS.PingIntervalSeconds = 0 }},
		{"wss reserved", func(c *Config) { c.Server.Transports.WSS.Enabled = true }},
		{"bad mqtt listen", func(c *Config) { c.Server.Transports.MQTT.Listen = "not-an-address" }},
		{"non-positive mqtt keepalive", func(c *Config) { c.Server.Transports.MQTT.KeepAliveSeconds = 0 }},
		{"integrity reserved", func(c *Config) { c.Protocol.Integrity = true }},
		{"mock requires transport", func(c *Config) {
			c.Server.Transports.WS.Enabled = false
			c.Server.Transports.MQTT.Enabled = false
		}},
		{"invalid controller endpoint id", func(c *Config) { c.Controller.EndpointID = "bad id" }},
		{"invalid mock endpoint id", func(c *Config) { c.MockAgent.EndpointID = "bad id" }},
		{"zero log max size", func(c *Config) { c.Log.MaxSizeMB = 0 }},
		{"negative log backups", func(c *Config) { c.Log.MaxBackups = -1 }},
		{"negative log age", func(c *Config) { c.Log.MaxAgeDays = -1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected invalid config to be rejected")
			}
		})
	}
}
