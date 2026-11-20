//go:build !windows

package platform

import (
	"os"
	"path/filepath"
)

// ClaudeDir is ~/.claude.
func ClaudeDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}
