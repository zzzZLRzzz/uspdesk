package settings

import "uspdesk/internal/config"

// ConfigRepository persists startup settings and controller identity.
type ConfigRepository interface {
	LoadOrCreate() (config.Config, error)
	Save(config.Config) error
	Path() string
}
