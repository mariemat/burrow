package platform

import (
	"os"
	"path/filepath"
)

// AppDataDir is %APPDATA%\burrow.
func AppDataDir() string {
	if d := os.Getenv("APPDATA"); d != "" {
		return filepath.Join(d, "burrow")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "AppData", "Roaming", "burrow")
}

// MigrateLegacyAppData is a no-op outside macOS.
func MigrateLegacyAppData() {}
