package platform

import (
	"os"
	"path/filepath"
	"runtime"
)

// DefaultDataDir returns the per-user data directory for uspdesk.
func DefaultDataDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "uspdesk")
		}
	}
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return filepath.Join(d, "uspdesk")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".uspdesk")
	}
	return "uspdesk-data"
}
