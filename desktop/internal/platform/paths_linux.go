//go:build !darwin && !windows

package platform

import (
	"os"
	"path/filepath"
)

// AppDataDir is $XDG_STATE_HOME/burrow (default ~/.local/state/burrow).
func AppDataDir() string {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" && filepath.IsAbs(d) {
		return filepath.Join(d, "burrow")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "burrow")
}

// MigrateLegacyAppData is a no-op outside macOS.
func MigrateLegacyAppData() {}
