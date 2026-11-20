package platform

import (
	"os"
	"path/filepath"
)

// AppDataDir is ~/Library/Application Support/burrow.
func AppDataDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "burrow")
}

// MigrateLegacyAppData moves the app's former "claudr" support dir to "burrow" once.
// It is explicit (not part of AppDataDir) so tests and the hook never move real data.
func MigrateLegacyAppData() {
	cur := AppDataDir()
	legacy := filepath.Join(filepath.Dir(cur), "claudr")
	if _, err := os.Stat(legacy); err != nil {
		return
	}
	if _, err := os.Stat(cur); err == nil {
		return
	}
	_ = os.Rename(legacy, cur)
}
