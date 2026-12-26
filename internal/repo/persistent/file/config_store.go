// Package file implements persistent repositories backed by files in the
// uspdesk data directory.
package file

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"uspdesk/internal/config"
	"uspdesk/internal/entity"
)

// ConfigStore loads and saves config.yaml. Controller identity is stored as
// controller.endpoint_id inside the same config file.
type ConfigStore struct {
	dataDir string
}

// NewConfigStore returns a config repository rooted at dataDir.
func NewConfigStore(dataDir string) *ConfigStore {
	return &ConfigStore{dataDir: dataDir}
}

// Path returns the config.yaml path under dataDir.
func Path(dataDir string) string {
	return filepath.Join(dataDir, "config.yaml")
}

// Path returns the backing config.yaml path.
func (s *ConfigStore) Path() string {
	return Path(s.dataDir)
}

// LoadOrCreate loads config.yaml, creating it with defaults when absent. If
// controller.endpoint_id is empty a uuid endpoint ID is generated and the
// updated config is persisted.
func (s *ConfigStore) LoadOrCreate() (config.Config, error) {
	path := s.Path()
	data, err := os.ReadFile(path)
	needSave := false
	cfg := config.Default()
	switch {
	case errors.Is(err, os.ErrNotExist):
		needSave = true
	case err != nil:
		return config.Config{}, fmt.Errorf("read config: %w", err)
	default:
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return config.Config{}, fmt.Errorf("parse %s: %w", path, err)
		}
	}
	if cfg.Controller.EndpointID == "" {
		generated, err := entity.GenerateEndpointID()
		if err != nil {
			return config.Config{}, fmt.Errorf("generate controller endpoint id: %w", err)
		}
		cfg.Controller.EndpointID = generated
		needSave = true
	}
	if err := cfg.Validate(); err != nil {
		return config.Config{}, fmt.Errorf("invalid config %s: %w", path, err)
	}
	if needSave {
		if err := s.Save(cfg); err != nil {
			return config.Config{}, err
		}
	}
	return cfg, nil
}

// Save validates and atomically writes config.yaml.
func (s *ConfigStore) Save(cfg config.Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
		return err
	}
	body, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	content := "# uspdesk configuration\n# Changes take effect after restarting uspdesk.\n" + string(body)
	path := s.Path()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
