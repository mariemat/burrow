package platform

import (
	"os"
	"path/filepath"
)

// ClaudeDir is %USERPROFILE%\.claude.
func ClaudeDir() string {
	home := os.Getenv("USERPROFILE")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".claude")
}
