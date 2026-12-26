package settings

import (
	"uspdesk/internal/config"
	"uspdesk/internal/entity"
)

// Service manages persisted controller settings and identity. Validation
// failures are returned as *entity.ValidationError so delivery layers can map
// them to HTTP 400 without knowing storage details.
type Service struct {
	repo ConfigRepository
}

// New returns a settings service backed by repo.
func New(repo ConfigRepository) *Service {
	return &Service{repo: repo}
}

// Config returns the settings currently persisted in config.yaml.
func (s *Service) Config() (config.Config, error) {
	return s.repo.LoadOrCreate()
}

// ConfigPath returns the config.yaml path shown in diagnostics.
func (s *Service) ConfigPath() string {
	return s.repo.Path()
}

// Identity returns the configured controller endpoint ID.
func (s *Service) Identity() (string, error) {
	cfg, err := s.repo.LoadOrCreate()
	if err != nil {
		return "", err
	}
	return cfg.Controller.EndpointID, nil
}

// UpdateIdentity validates and persists a new controller endpoint ID.
func (s *Service) UpdateIdentity(endpointID string) (string, error) {
	if err := entity.ValidateEndpointID(endpointID); err != nil {
		return "", &entity.ValidationError{Message: err.Error()}
	}
	cfg, err := s.repo.LoadOrCreate()
	if err != nil {
		return "", err
	}
	cfg.Controller.EndpointID = endpointID
	if err := s.repo.Save(cfg); err != nil {
		return "", err
	}
	return endpointID, nil
}

// UpdateWSTransport validates and persists WebSocket transport settings.
func (s *Service) UpdateWSTransport(next config.WSTransportConfig) (config.WSTransportConfig, error) {
	cfg, err := s.repo.LoadOrCreate()
	if err != nil {
		return config.WSTransportConfig{}, err
	}
	cfg.Server.Transports.WS = next
	if err := cfg.Validate(); err != nil {
		return config.WSTransportConfig{}, &entity.ValidationError{Message: err.Error()}
	}
	if err := s.repo.Save(cfg); err != nil {
		return config.WSTransportConfig{}, err
	}
	return cfg.Server.Transports.WS, nil
}

// UpdateMQTTTransport validates and persists MQTT transport settings.
func (s *Service) UpdateMQTTTransport(next config.MQTTTransportConfig) (config.MQTTTransportConfig, error) {
	cfg, err := s.repo.LoadOrCreate()
	if err != nil {
		return config.MQTTTransportConfig{}, err
	}
	cfg.Server.Transports.MQTT = next
	if err := cfg.Validate(); err != nil {
		return config.MQTTTransportConfig{}, &entity.ValidationError{Message: err.Error()}
	}
	if err := s.repo.Save(cfg); err != nil {
		return config.MQTTTransportConfig{}, err
	}
	return cfg.Server.Transports.MQTT, nil
}
