package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"gopkg.in/natefinch/lumberjack.v2"
)

// LogFilePath returns the absolute path where this app's rotating log file lives.
// Location: $TMPDIR/<appName>/<appName>.log
func LogFilePath(appName string) string {
	return filepath.Join(os.TempDir(), appName, appName+".log")
}

// InitLogging configures slog with lumberjack rotation. Rules baked in:
//   - file only (no stdout — a desktop app has no useful stdout)
//   - 1 MB max size per file, 5 rotated files kept, gzip compressed
//   - level: INFO by default; DEBUG only when `debug` is true
//
// Call this exactly ONCE from main() AFTER flag.Parse(). The returned logger
// is also installed as the default via slog.SetDefault, so package-level
// slog.Info/Error/Debug calls elsewhere in the app pick up the same sink.
func InitLogging(appName string, debug bool) *slog.Logger {
	logPath := LogFilePath(appName)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		// Fall back to stderr — better to be noisy than silent about a logging bug.
		fallback := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
		fallback.Error("could not create log directory; falling back to stderr", "path", filepath.Dir(logPath), "err", err)
		slog.SetDefault(fallback)
		return fallback
	}

	rotator := &lumberjack.Logger{
		Filename:   logPath,
		MaxSize:    1,     // MB
		MaxBackups: 5,     // keep 5 old files
		MaxAge:     30,    // days
		Compress:   true,  // gzip rotated files
		LocalTime:  true,
	}

	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
	}

	handler := slog.NewTextHandler(io.Writer(rotator), &slog.HandlerOptions{
		Level: level,
	})
	logger := slog.New(handler)
	slog.SetDefault(logger)
	return logger
}
