package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"sync/atomic"

	"burrow/desktop/internal/pty"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the Wails-bound object.
type App struct {
	ctx context.Context
	pty *pty.Manager
	seq atomic.Int64
}

// NewTerminalResult is returned to the frontend by NewTerminal.
type NewTerminalResult struct {
	ID    string `json:"id"`
	WsURL string `json:"wsUrl"`
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	m, err := pty.NewManager(func(id string, code int) {
		slog.Info("pane exited", "id", id, "code", code)
		wailsruntime.EventsEmit(ctx, "pane:exit", id, code)
	})
	if err != nil {
		slog.Error("pty manager", "err", err)
		return
	}
	a.pty = m
}

func (a *App) shutdown(_ context.Context) {
	if a.pty != nil {
		_ = a.pty.Close()
	}
}

// DefaultShell returns the user's $SHELL, falling back to /bin/sh.
func DefaultShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	if p, err := exec.LookPath("sh"); err == nil {
		return p
	}
	return "/bin/sh"
}

// NewTerminal starts argv (default: login $SHELL) in cwd (default: $HOME) and
// returns the pane id plus the token-bearing loopback WebSocket URL.
func (a *App) NewTerminal(cwd string, argv []string) (NewTerminalResult, error) {
	if a.pty == nil {
		return NewTerminalResult{}, fmt.Errorf("pty manager not running")
	}
	if cwd == "" {
		cwd, _ = os.UserHomeDir()
	}
	if len(argv) == 0 {
		argv = []string{DefaultShell(), "-l"}
	}
	id := fmt.Sprintf("pane-%d", a.seq.Add(1))
	if err := a.pty.Start(id, cwd, argv, nil, 80, 24); err != nil {
		slog.Error("start pane", "err", err)
		return NewTerminalResult{}, err
	}
	return NewTerminalResult{ID: id, WsURL: a.pty.URL(id)}, nil
}

// CloseTerminal kills the pane's process.
func (a *App) CloseTerminal(id string) error {
	if a.pty == nil {
		return nil
	}
	return a.pty.Kill(id)
}
