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
	if !ws.Enabled || ws.Listen != "0.0.0.0:8080" || ws.Path != "/usp" || ws.PingIntervalSeconds != 20 || ws.PongTimeoutSeconds != 60 || ws.SingleSessionPolicy != "replace" {
		t.Fatalf("unexpected ws defaults: %+v", ws)
	}
	mqtt := cfg.Server.Transports.MQTT
	if !mqtt.Enabled || mqtt.Listen != "0.0.0.0:1883" || mqtt.KeepAliveSeconds != 30 {
		t.Fatalf("unexpected mqtt defaults: %+v", mqtt)
	}
	wss := cfg.Server.Transports.WSS
	if !wss.Enabled || wss.Listen != "0.0.0.0:8443" || wss.Path != "/usp" || wss.TLS.CertFile != "certs/server.crt" || wss.TLS.KeyFile != "certs/server.key" || wss.TLS.MinVersion != "1.2" {
		t.Fatalf("unexpected wss defaults: %+v", wss)
	}
	mqtts := cfg.Server.Transports.MQTTS
	if !mqtts.Enabled || mqtts.Listen != "0.0.0.0:8883" || mqtts.KeepAliveSeconds != 30 || mqtts.TLS.CertFile != "certs/server.crt" {
		t.Fatalf("unexpected mqtts defaults: %+v", mqtts)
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
		{"wss enabled without cert", func(c *Config) {
			c.Server.Transports.WSS.Enabled = true
			c.Server.Transports.WSS.TLS.CertFile = ""
		}},
		{"wss enabled without key", func(c *Config) {
			c.Server.Transports.WSS.Enabled = true
			c.Server.Transports.WSS.TLS.KeyFile = " "
		}},
		{"wss mTLS without client CA", func(c *Config) {
			c.Server.Transports.WSS.Enabled = true
			c.Server.Transports.WSS.TLS.RequireClientCert = true
		}},
		{"wss bad min version", func(c *Config) {
			c.Server.Transports.WSS.Enabled = true
			c.Server.Transports.WSS.TLS.MinVersion = "1.0"
		}},
		{"mqtts enabled without cert", func(c *Config) {
			c.Server.Transports.MQTTS.Enabled = true
			c.Server.Transports.MQTTS.TLS.CertFile = ""
		}},
		{"bad mqtt listen", func(c *Config) { c.Server.Transports.MQTT.Listen = "not-an-address" }},
		{"non-positive mqtt keepalive", func(c *Config) { c.Server.Transports.MQTT.KeepAliveSeconds = 0 }},
		{"integrity reserved", func(c *Config) { c.Protocol.Integrity = true }},
		{"mock requires transport", func(c *Config) {
			c.Server.Transports.WS.Enabled = false
			c.Server.Transports.WSS.Enabled = false
			c.Server.Transports.MQTT.Enabled = false
			c.Server.Transports.MQTTS.Enabled = false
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

func TestValidWSSAndMQTTSConfig(t *testing.T) {
	cfg := Default()
	cfg.Server.Transports.WSS.Enabled = true
	cfg.Server.Transports.WSS.TLS.ClientCAFile = "certs/ca.crt"
	cfg.Server.Transports.WSS.TLS.RequireClientCert = true
	cfg.Server.Transports.MQTTS.Enabled = true
	cfg.Server.Transports.MQTTS.TLS.MinVersion = "1.3"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid TLS transport config: %v", err)
	}
}
