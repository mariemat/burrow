package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"
)

// CrashFilePath is where the stack trace of a fatal crash is written, next to the log file.
func CrashFilePath(appName string) string {
	return filepath.Join(os.TempDir(), appName, appName+"-crash.log")
}

// captureCrashes makes the Go runtime also write the stack trace of an unrecovered panic or fatal error to
// CrashFilePath. A Windows GUI program has no usable stderr, so without this a crash leaves no trace at all.
func captureCrashes(logger *slog.Logger) {
	path := CrashFilePath(logName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		logger.Warn("crash log unavailable", "path", path, "err", err)
		return
	}
	_, _ = f.WriteString("--- Burrow " + Version + " started " + time.Now().Format(time.RFC3339) + "\n")
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		logger.Warn("SetCrashOutput failed", "err", err)
	}
}
