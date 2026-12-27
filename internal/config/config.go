package config

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"uspdesk/internal/entity"
)

type Config struct {
	Server     ServerConfig     `yaml:"server" json:"server"`
	Controller ControllerConfig `yaml:"controller" json:"controller"`
	Log        LogConfig        `yaml:"log" json:"log"`
	MockAgent  MockAgentConfig  `yaml:"mock_agent" json:"mock_agent"`
	Protocol   ProtocolConfig   `yaml:"protocol" json:"protocol"`
}

// Default transport listeners.
const (
	DefaultWSListen    = "0.0.0.0:8080"
	DefaultWSSListen   = "0.0.0.0:8443"
	DefaultMQTTListen  = "0.0.0.0:1883"
	DefaultMQTTSListen = "0.0.0.0:8883"
)

// WSTransportConfig holds settings for the plaintext WebSocket transport.
type WSTransportConfig struct {
	Enabled             bool                 `yaml:"enabled" json:"enabled"`
	Listen              string               `yaml:"listen" json:"listen"`
	Path                string               `yaml:"path" json:"path"`
	PingIntervalSeconds int                  `yaml:"ping_interval_seconds" json:"ping_interval_seconds"`
	PongTimeoutSeconds  int                  `yaml:"pong_timeout_seconds" json:"pong_timeout_seconds"`
	SingleSessionPolicy entity.SessionPolicy `yaml:"single_session_policy" json:"single_session_policy"`
}

// TLSConfig holds certificate settings shared by the WSS and MQTTS
// transports. Relative paths are resolved against the data directory.
type TLSConfig struct {
	CertFile          string `yaml:"cert_file" json:"cert_file"`
	KeyFile           string `yaml:"key_file" json:"key_file"`
	ClientCAFile      string `yaml:"client_ca_file" json:"client_ca_file"`
	RequireClientCert bool   `yaml:"require_client_cert" json:"require_client_cert"`
	MinVersion        string `yaml:"min_version" json:"min_version"`
}

// WSSTransportConfig holds settings for the TLS WebSocket transport.
type WSSTransportConfig struct {
	Enabled             bool                 `yaml:"enabled" json:"enabled"`
	Listen              string               `yaml:"listen" json:"listen"`
	Path                string               `yaml:"path" json:"path"`
	PingIntervalSeconds int                  `yaml:"ping_interval_seconds" json:"ping_interval_seconds"`
	PongTimeoutSeconds  int                  `yaml:"pong_timeout_seconds" json:"pong_timeout_seconds"`
	SingleSessionPolicy entity.SessionPolicy `yaml:"single_session_policy" json:"single_session_policy"`
	TLS                 TLSConfig            `yaml:"tls" json:"tls"`
}

// MQTTTransportConfig holds settings for the built-in MQTT 5 broker transport.
type MQTTTransportConfig struct {
	Enabled          bool   `yaml:"enabled" json:"enabled"`
	Listen           string `yaml:"listen" json:"listen"`
	KeepAliveSeconds int    `yaml:"keepalive_seconds" json:"keepalive_seconds"`
}

// MQTTSTransportConfig holds settings for the MQTT over TLS broker transport.
type MQTTSTransportConfig struct {
	Enabled          bool      `yaml:"enabled" json:"enabled"`
	Listen           string    `yaml:"listen" json:"listen"`
	KeepAliveSeconds int       `yaml:"keepalive_seconds" json:"keepalive_seconds"`
	TLS              TLSConfig `yaml:"tls" json:"tls"`
}

// TransportsConfig groups all transports; each transport owns its settings.
type TransportsConfig struct {
	WS    WSTransportConfig    `yaml:"ws" json:"ws"`
	WSS   WSSTransportConfig   `yaml:"wss" json:"wss"`
	MQTT  MQTTTransportConfig  `yaml:"mqtt" json:"mqtt"`
	MQTTS MQTTSTransportConfig `yaml:"mqtts" json:"mqtts"`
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

type ControllerConfig struct {
	EndpointID string `yaml:"endpoint_id" json:"endpoint_id"`
}

func Default() Config {
	var c Config
	c.Server.UI.Listen = "127.0.0.1:0"
	c.Server.Transports.WS = WSTransportConfig{
		Enabled:             true,
		Listen:              DefaultWSListen,
		Path:                "/usp",
		PingIntervalSeconds: 20,
		PongTimeoutSeconds:  60,
		SingleSessionPolicy: entity.SessionPolicyReplace,
	}
	c.Server.Transports.WSS = WSSTransportConfig{
		Enabled:             true,
		Listen:              DefaultWSSListen,
		Path:                "/usp",
		PingIntervalSeconds: 20,
		PongTimeoutSeconds:  60,
		SingleSessionPolicy: entity.SessionPolicyReplace,
		TLS:                 defaultTLSConfig(),
	}
	c.Server.Transports.MQTT = MQTTTransportConfig{
		Enabled:          true,
		Listen:           DefaultMQTTListen,
		KeepAliveSeconds: 30,
	}
	c.Server.Transports.MQTTS = MQTTSTransportConfig{
		Enabled:          true,
		Listen:           DefaultMQTTSListen,
		KeepAliveSeconds: 30,
		TLS:              defaultTLSConfig(),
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

// Default TLS file paths (relative to the data directory). uspdesk generates
// a self-signed certificate at these paths when they do not exist yet.
const (
	DefaultTLSCertFile = "certs/server.crt"
	DefaultTLSKeyFile  = "certs/server.key"
)

func defaultTLSConfig() TLSConfig {
	return TLSConfig{
		CertFile:   DefaultTLSCertFile,
		KeyFile:    DefaultTLSKeyFile,
		MinVersion: "1.2",
	}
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

func validateWebSocketTransport(field, listen, path string, pingSec, pongSec int, policy entity.SessionPolicy) error {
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
	case entity.SessionPolicyReplace, entity.SessionPolicyReject:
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

func validateTLS(field string, tls TLSConfig) error {
	if strings.TrimSpace(tls.CertFile) == "" {
		return fmt.Errorf("%s.tls.cert_file must not be empty", field)
	}
	if strings.TrimSpace(tls.KeyFile) == "" {
		return fmt.Errorf("%s.tls.key_file must not be empty", field)
	}
	if tls.RequireClientCert && strings.TrimSpace(tls.ClientCAFile) == "" {
		return fmt.Errorf("%s.tls.client_ca_file must not be empty when require_client_cert is enabled", field)
	}
	switch strings.TrimSpace(tls.MinVersion) {
	case "", "1.2", "1.3":
	default:
		return fmt.Errorf("%s.tls.min_version must be 1.2 or 1.3", field)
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
		if err := validateTLS("server.transports.wss", wss.TLS); err != nil {
			return err
		}
	}
	mqttCfg := c.Server.Transports.MQTT
	if err := validateMQTTTransport("server.transports.mqtt", mqttCfg.Listen, mqttCfg.KeepAliveSeconds); err != nil {
		return err
	}
	mqttsCfg := c.Server.Transports.MQTTS
	if err := validateMQTTTransport("server.transports.mqtts", mqttsCfg.Listen, mqttsCfg.KeepAliveSeconds); err != nil {
		return err
	}
	if mqttsCfg.Enabled {
		if err := validateTLS("server.transports.mqtts", mqttsCfg.TLS); err != nil {
			return err
		}
	}
	if c.Protocol.Integrity {
		return errors.New("protocol.integrity is reserved and not implemented yet")
	}
	if c.Controller.EndpointID != "" {
		if err := entity.ValidateEndpointID(c.Controller.EndpointID); err != nil {
			return fmt.Errorf("controller.endpoint_id: %w", err)
		}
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
		if !ws.Enabled && !wss.Enabled && !mqttCfg.Enabled && !mqttsCfg.Enabled {
			return errors.New("mock_agent.enabled requires at least one enabled transport (ws, wss, mqtt, mqtts)")
		}
		if strings.TrimSpace(c.MockAgent.EndpointID) == "" {
			return errors.New("mock_agent.endpoint_id must not be empty")
		}
		if err := entity.ValidateEndpointID(c.MockAgent.EndpointID); err != nil {
			return fmt.Errorf("mock_agent.endpoint_id: %w", err)
		}
	}
	return nil
}
