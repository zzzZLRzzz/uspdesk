package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// WSTransportConfig holds settings for the plaintext WebSocket transport.
type WSTransportConfig struct {
	Enabled             bool   `yaml:"enabled" json:"enabled"`
	Listen              string `yaml:"listen" json:"listen"`
	Path                string `yaml:"path" json:"path"`
	PingIntervalSeconds int    `yaml:"ping_interval_seconds" json:"ping_interval_seconds"`
	PongTimeoutSeconds  int    `yaml:"pong_timeout_seconds" json:"pong_timeout_seconds"`
	SingleSessionPolicy string `yaml:"single_session_policy" json:"single_session_policy"`
}

// WSSTransportConfig is reserved for a future TLS WebSocket transport.
type WSSTransportConfig struct {
	Enabled             bool   `yaml:"enabled" json:"enabled"`
	Listen              string `yaml:"listen" json:"listen"`
	Path                string `yaml:"path" json:"path"`
	PingIntervalSeconds int    `yaml:"ping_interval_seconds" json:"ping_interval_seconds"`
	PongTimeoutSeconds  int    `yaml:"pong_timeout_seconds" json:"pong_timeout_seconds"`
	SingleSessionPolicy string `yaml:"single_session_policy" json:"single_session_policy"`
	CertFile            string `yaml:"cert_file" json:"cert_file"`
	KeyFile             string `yaml:"key_file" json:"key_file"`
	ClientCAFile        string `yaml:"client_ca_file" json:"client_ca_file"`
	RequireClientCert   bool   `yaml:"require_client_cert" json:"require_client_cert"`
}

// MQTTTransportConfig holds settings for the built-in MQTT 5 broker transport.
type MQTTTransportConfig struct {
	Enabled          bool   `yaml:"enabled" json:"enabled"`
	Listen           string `yaml:"listen" json:"listen"`
	KeepAliveSeconds int    `yaml:"keepalive_seconds" json:"keepalive_seconds"`
}

// TransportsConfig groups all transports; each transport owns its settings.
type TransportsConfig struct {
	WS   WSTransportConfig   `yaml:"ws" json:"ws"`
	WSS  WSSTransportConfig  `yaml:"wss" json:"wss"`
	MQTT MQTTTransportConfig `yaml:"mqtt" json:"mqtt"`
}

type UIConfig struct {
	Listen string `yaml:"listen" json:"listen"`
}

type ServerConfig struct {
	UI         UIConfig         `yaml:"ui" json:"ui"`
	Transports TransportsConfig `yaml:"transports" json:"transports"`
}

// LogConfig controls the text log and its size-based rotation.
type LogConfig struct {
	Level      string `yaml:"level" json:"level"`
	MaxSizeMB  int    `yaml:"max_size_mb" json:"max_size_mb"`
	MaxBackups int    `yaml:"max_backups" json:"max_backups"`
	MaxAgeDays int    `yaml:"max_age_days" json:"max_age_days"`
	Compress   bool   `yaml:"compress" json:"compress"`
}

type MockAgentConfig struct {
	Enabled    bool   `yaml:"enabled" json:"enabled"`
	EndpointID string `yaml:"endpoint_id" json:"endpoint_id"`
}

type ProtocolConfig struct {
	Integrity bool `yaml:"integrity" json:"integrity"`
}

type Config struct {
	Server    ServerConfig    `yaml:"server" json:"server"`
	Log       LogConfig       `yaml:"log" json:"log"`
	MockAgent MockAgentConfig `yaml:"mock_agent" json:"mock_agent"`
	Protocol  ProtocolConfig  `yaml:"protocol" json:"protocol"`
}

func Default() Config {
	var c Config
	c.Server.UI.Listen = "127.0.0.1:0"
	c.Server.Transports.WS = WSTransportConfig{
		Enabled:             true,
		Listen:              "0.0.0.0:8090",
		Path:                "/usp",
		PingIntervalSeconds: 20,
		PongTimeoutSeconds:  60,
		SingleSessionPolicy: "replace",
	}
	c.Server.Transports.WSS = WSSTransportConfig{
		Enabled:             false,
		Listen:              "0.0.0.0:8443",
		Path:                "/usp",
		PingIntervalSeconds: 20,
		PongTimeoutSeconds:  60,
		SingleSessionPolicy: "replace",
	}
	c.Server.Transports.MQTT = MQTTTransportConfig{
		Enabled:          true,
		Listen:           "0.0.0.0:1883",
		KeepAliveSeconds: 30,
	}
	c.Log = LogConfig{
		Level:      "info",
		MaxSizeMB:  20,
		MaxBackups: 5,
		MaxAgeDays: 30,
		Compress:   true,
	}
	c.MockAgent.Enabled = true
	c.MockAgent.EndpointID = "self::mock-cpe-001"
	c.Protocol.Integrity = false
	return c
}

func Path(dataDir string) string {
	return filepath.Join(dataDir, "config.yaml")
}

// LoadOrCreate loads config.yaml from dataDir, creating it with defaults when
// absent.
func LoadOrCreate(dataDir string) (Config, error) {
	path := Path(dataDir)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg := Default()
		if err := cfg.Save(dataDir); err != nil {
			return Config{}, err
		}
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	cfg := Default()
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return cfg, nil
}

func (c Config) Save(dataDir string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	body, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	content := "# uspdesk configuration\n# Changes take effect after restarting uspdesk.\n" + string(body)
	return os.WriteFile(Path(dataDir), []byte(content), 0o600)
}

func validateListen(field, addr string) error {
	if strings.TrimSpace(addr) == "" {
		return fmt.Errorf("%s must not be empty", field)
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%s must be host:port: %v", field, err)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 0 || n > 65535 {
		return fmt.Errorf("%s has invalid port %q", field, port)
	}
	return nil
}

func validateWebSocketTransport(field, listen, path string, pingSec, pongSec int, policy string) error {
	if err := validateListen(field+".listen", listen); err != nil {
		return err
	}
	if !strings.HasPrefix(path, "/") {
		return fmt.Errorf("%s.path must start with /", field)
	}
	if pingSec <= 0 {
		return fmt.Errorf("%s.ping_interval_seconds must be greater than 0", field)
	}
	if pongSec <= 0 {
		return fmt.Errorf("%s.pong_timeout_seconds must be greater than 0", field)
	}
	switch policy {
	case "replace", "reject":
	default:
		return fmt.Errorf("%s.single_session_policy must be replace or reject", field)
	}
	return nil
}

func validateMQTTTransport(field, listen string, keepAliveSec int) error {
	if err := validateListen(field+".listen", listen); err != nil {
		return err
	}
	if keepAliveSec <= 0 {
		return fmt.Errorf("%s.keepalive_seconds must be greater than 0", field)
	}
	return nil
}

func (c Config) Validate() error {
	if err := validateListen("server.ui.listen", c.Server.UI.Listen); err != nil {
		return err
	}

	ws := c.Server.Transports.WS
	if err := validateWebSocketTransport("server.transports.ws", ws.Listen, ws.Path, ws.PingIntervalSeconds, ws.PongTimeoutSeconds, ws.SingleSessionPolicy); err != nil {
		return err
	}
	wss := c.Server.Transports.WSS
	if err := validateWebSocketTransport("server.transports.wss", wss.Listen, wss.Path, wss.PingIntervalSeconds, wss.PongTimeoutSeconds, wss.SingleSessionPolicy); err != nil {
		return err
	}
	if wss.Enabled {
		return errors.New("server.transports.wss.enabled is reserved and not implemented yet")
	}
	mqttCfg := c.Server.Transports.MQTT
	if err := validateMQTTTransport("server.transports.mqtt", mqttCfg.Listen, mqttCfg.KeepAliveSeconds); err != nil {
		return err
	}
	if c.Protocol.Integrity {
		return errors.New("protocol.integrity is reserved and not implemented yet")
	}

	switch strings.ToLower(c.Log.Level) {
	case "debug", "info", "warn", "error":
	default:
		return errors.New("log.level must be one of debug/info/warn/error")
	}
	if c.Log.MaxSizeMB <= 0 {
		return errors.New("log.max_size_mb must be greater than 0")
	}
	if c.Log.MaxBackups < 0 {
		return errors.New("log.max_backups must not be negative")
	}
	if c.Log.MaxAgeDays < 0 {
		return errors.New("log.max_age_days must not be negative")
	}
	if c.MockAgent.Enabled {
		if !ws.Enabled && !mqttCfg.Enabled {
			return errors.New("mock_agent.enabled requires server.transports.ws.enabled or server.transports.mqtt.enabled")
		}
		if strings.TrimSpace(c.MockAgent.EndpointID) == "" {
			return errors.New("mock_agent.endpoint_id must not be empty")
		}
	}
	return nil
}
