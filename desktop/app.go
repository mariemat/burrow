package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"burrow/desktop/internal/control"
	"burrow/desktop/internal/core"
	"burrow/desktop/internal/model"
	"burrow/desktop/internal/pty"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App is the Wails-bound object: a thin shell over model.Model plus the pty manager, the control channel
// and the native menu. Every exported method is callable from the frontend.
type App struct {
	ctx   context.Context
	pty   *pty.Manager
	model *model.Model

	emitMu    sync.Mutex
	emitTimer *time.Timer
	menu      *appMenu
	quitOnce  sync.Once
}

func NewApp() *App { return &App{} }

// DefaultShell returns the argv of the login shell used for panes.
func DefaultShell() []string {
	if runtime.GOOS == "windows" {
		if p, err := exec.LookPath("powershell.exe"); err == nil {
			return []string{p, "-NoLogo"}
		}
		return []string{os.Getenv("COMSPEC")}
	}
	sh := os.Getenv("SHELL")
	if sh == "" {
		if p, err := exec.LookPath("sh"); err == nil {
			sh = p
		} else {
			sh = "/bin/sh"
		}
	}
	return []string{sh, "-l"}
}

// resolveHookBinary: BURROW_HOOK_BIN, else burrow-hook next to the app binary (built by scripts/build.sh),
// else the dev-tree build output.
func resolveHookBinary() string {
	if p := os.Getenv("BURROW_HOOK_BIN"); p != "" {
		return p
	}
	name := "burrow-hook"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	exe, err := os.Executable()
	if err != nil {
		return name
	}
	if r, e := filepath.EvalSymlinks(exe); e == nil {
		exe = r
	}
	next := filepath.Join(filepath.Dir(exe), name)
	if _, e := os.Stat(next); e == nil {
		return next
	}
	if cwd, e := os.Getwd(); e == nil {
		for _, c := range []string{filepath.Join(cwd, "build", "bin", name), filepath.Join(cwd, name)} {
			if _, e := os.Stat(c); e == nil {
				return c
			}
		}
	}
	return next
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	m, err := pty.NewManager(func(id string, code int) {
		slog.Info("pane exited", "id", id, "code", code)
		if a.model != nil {
			a.model.PaneExited(id, code)
		}
	})
	if err != nil {
		slog.Error("pty manager", "err", err)
		return
	}
	a.pty = m
	paths := core.DefaultPaths()
	bin := os.Getenv("BURROW_CLAUDE_BIN")
	hook := resolveHookBinary()
	a.model = model.New(model.Options{
		Paths: paths, Terms: m, HookBinary: hook, ClaudeBin: bin, Shell: DefaultShell(),
		Changed: a.scheduleEmit,
		Alert: func(title, msg string) {
			wailsruntime.EventsEmit(ctx, "ui:alert", map[string]string{"title": title, "message": msg})
		},
		Focus: func(t string) { wailsruntime.EventsEmit(ctx, "ui:focus", t) },
		Quit:  func() { a.quitApp() },
	})
	slog.Info("model", "claudeDir", paths.ClaudeDir, "stateDir", paths.AppSupportDir, "settings", paths.SettingsFile(),
		"claudeBin", bin, "hookBinary", hook)
	a.model.Start(ctx)
	if cf := os.Getenv("BURROW_CONTROL_FILE"); cf != "" {
		ch := &control.Channel{Path: cf, Exec: a.execControl}
		go ch.Run(ctx)
		slog.Info("control channel", "file", cf)
	}
	a.scheduleEmit()
}

func (a *App) shutdown(_ context.Context) {
	if a.model != nil {
		a.model.Shutdown()
	}
	if a.pty != nil {
		_ = a.pty.Close()
	}
}

func (a *App) quitApp() {
	a.quitOnce.Do(func() { go wailsruntime.Quit(a.ctx) })
}

// scheduleEmit coalesces model changes into one "state" event (max ~25/s) and then syncs the menu.
func (a *App) scheduleEmit() {
	a.emitMu.Lock()
	defer a.emitMu.Unlock()
	if a.emitTimer != nil {
		return
	}
	a.emitTimer = time.AfterFunc(40*time.Millisecond, func() {
		a.emitMu.Lock()
		a.emitTimer = nil
		a.emitMu.Unlock()
		if a.model == nil || a.ctx == nil {
			return
		}
		st := a.model.State()
		wailsruntime.EventsEmit(a.ctx, "state", st)
		if a.menu != nil {
			a.menu.sync(a.ctx, st)
		}
	})
}

func (a *App) uiEvent(name string, data ...any) {
	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, name, data...)
	}
}

// ---- bound methods ---------------------------------------------------------------------------------

type About struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Author    string `json:"author"`
	LogFile   string `json:"logFile"`
	ClaudeDir string `json:"claudeDir"`
	StateDir  string `json:"stateDir"`
	Icon      string `json:"icon"` // data: URL of the app icon
}

func (a *App) GetAbout() About {
	p := core.DefaultPaths()
	return About{Name: AppName, Version: Version, Author: "", LogFile: LogFilePath(logName),
		ClaudeDir: p.ClaudeDir, StateDir: p.AppSupportDir,
		Icon: "data:image/png;base64," + base64.StdEncoding.EncodeToString(aboutIconBytes)}
}

func (a *App) GetState() model.UIState {
	if a.model == nil {
		return model.UIState{Sections: []core.SessionSection{}, Owned: []string{}, Layouts: map[string]model.LayoutDTO{}}
	}
	return a.model.State()
}

func (a *App) SetSearch(s string)         { a.model.SetSearch(s) }
func (a *App) SetScope(s string)          { a.model.SetScope(s) }
func (a *App) SetFilter(s string)         { a.model.SetFilter(s) }
func (a *App) SetSort(s string)           { a.model.SetSort(s) }
func (a *App) SetGroupByCwd(b bool)       { a.model.SetGroupByCwd(b) }
func (a *App) SetNeedsMeFirst(b bool)     { a.model.SetNeedsMeFirst(b) }
func (a *App) SetPermissionMode(s string) { a.model.SetPermissionMode(s) }

func (a *App) Select(id string, show bool)              { a.model.Select(id, show) }
func (a *App) MoveSelection(delta int)                  { a.model.MoveSelection(delta) }
func (a *App) Open(id string) (model.OpenResult, error) { return a.model.Open(id) }
func (a *App) OpenStarred(n int) error                  { return a.model.OpenStarred(n) }
func (a *App) ResumeIn(id, cwd string) error            { return a.model.ResumeIn(id, cwd) }
func (a *App) PerformImport(id, cwd string, dontAsk bool) error {
	return a.model.PerformImport(id, cwd, dontAsk)
}
func (a *App) NewSession(cwd string) (string, error)            { return a.model.NewSession(cwd) }
func (a *App) CloseSession(id string) error                     { return a.model.CloseSession(id) }
func (a *App) ToggleStar(id string) (bool, error)               { return a.model.ToggleStar(id) }
func (a *App) Rename(id, name string) error                     { return a.model.Rename(id, name) }
func (a *App) PlanDestroy(id string) (model.DestroyPlan, error) { return a.model.PlanDestroy(id) }
func (a *App) Destroy(id string, keepWorktree bool) (model.DestroyResult, error) {
	return a.model.Destroy(id, keepWorktree)
}
func (a *App) SplitRight() error                  { return a.model.SplitRight() }
func (a *App) SplitDown() error                   { return a.model.SplitDown() }
func (a *App) CloseShell() bool                   { return a.model.CloseShell() }
func (a *App) MoveFocus(dir string) bool          { return a.model.MoveFocus(dir) }
func (a *App) FocusPane(sessionID, paneID string) { a.model.FocusPane(sessionID, paneID) }
func (a *App) SetRatio(sessionID string, node int, ratio float64) {
	a.model.SetRatio(sessionID, node, ratio)
}
func (a *App) RecentCwds() []string                        { return a.model.RecentCwds() }
func (a *App) DefaultNewCwd() string                       { return a.model.DefaultNewCwd() }
func (a *App) HooksInfo() model.HooksInfo                  { return a.model.HooksInfo() }
func (a *App) InstallHooks() (core.InstallResult, error)   { return a.model.InstallHooks() }
func (a *App) UninstallHooks() (core.InstallResult, error) { return a.model.UninstallHooks() }

// PickDirectory shows the native directory chooser; "" when cancelled.
func (a *App) PickDirectory(start string) (string, error) {
	return wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{Title: "Choose Directory", DefaultDirectory: start})
}

// SavePastedImage stores an image pasted into a terminal pane (base64 data, ext = png/jpg/gif/webp) in a
// private temp directory and returns its path. The frontend pastes that path into the pane, which Claude
// Code turns into an image attachment. Files older than a day are pruned on every call.
func (a *App) SavePastedImage(dataB64, ext string) (string, error) {
	const maxBytes = 50 << 20
	switch ext {
	case "png", "jpg", "gif", "webp":
	default:
		ext = "png"
	}
	if base64.StdEncoding.DecodedLen(len(dataB64)) > maxBytes {
		return "", fmt.Errorf("pasted image is larger than %d MB", maxBytes>>20)
	}
	raw, err := base64.StdEncoding.DecodeString(dataB64)
	if err != nil {
		return "", fmt.Errorf("decode pasted image: %w", err)
	}
	dir := filepath.Join(os.TempDir(), "burrow-paste")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if old, err := os.ReadDir(dir); err == nil {
		for _, e := range old {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
	path := filepath.Join(dir, fmt.Sprintf("paste-%d.%s", time.Now().UnixNano(), ext))
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// ---- control channel -------------------------------------------------------------------------------

func (a *App) execControl(line string) string {
	cmd, arg, _ := control.Parse(line)
	m := a.model
	res := func(err error, ok string) string {
		if err != nil {
			return "error: " + err.Error()
		}
		return ok
	}
	switch cmd {
	case "new":
		id, err := m.NewSession(arg)
		return res(err, "ok new "+id)
	case "open":
		r, err := m.Open(arg)
		return res(err, "ok open "+r.Action)
	case "select":
		m.Select(arg, true)
		return "ok select"
	case "splitright":
		return res(m.SplitRight(), "ok")
	case "splitdown":
		return res(m.SplitDown(), "ok")
	case "closeshell":
		if !m.CloseShell() {
			return "no shell to close"
		}
		return "ok"
	case "focus":
		if !m.MoveFocus(arg) {
			return "no pane " + arg
		}
		return "ok"
	case "type":
		return res(m.TypeText(arg, false), "ok")
	case "typeclaude":
		return res(m.TypeText(arg, true), "ok")
	case "enter":
		return res(m.PressReturn(), "ok")
	case "search":
		m.SetSearch(arg)
		return "ok"
	case "scope":
		m.SetScope(arg)
		return "ok"
	case "group":
		m.SetGroupByCwd(arg == "1")
		return "ok"
	case "star":
		_, err := m.ToggleStar(arg)
		return res(err, "ok")
	case "rename":
		id, name, _ := strings.Cut(arg, " ")
		return res(m.Rename(id, name), "ok")
	case "destroy": // no prompt; "destroy <id> keep" keeps the worktree
		id, opt, _ := strings.Cut(arg, " ")
		plan, perr := m.PlanDestroy(id)
		if perr != nil {
			return "no row"
		}
		r, err := m.Destroy(id, strings.TrimSpace(opt) == "keep")
		kept := "-"
		if plan.Keep != nil {
			kept = plan.Keep.Path + ": " + plan.Keep.Reason
		} else if r.WorktreeKept != "" {
			kept = r.WorktreeKept
		}
		rem := "-"
		if r.WorktreeRemoved != "" {
			rem = r.WorktreeRemoved
		}
		return res(err, fmt.Sprintf("ok worktree=%s kept=%s errors=%d", rem, kept, len(r.Errors)))
	case "closesession":
		return res(m.CloseSession(arg), "ok")
	case "import":
		return res(m.PerformImport(arg, "", false), "ok import")
	case "hooks": // hooks install|remove|status
		switch strings.TrimSpace(arg) {
		case "install":
			r, err := m.InstallHooks()
			return res(err, fmt.Sprintf("ok installed changed=%v", r.Changed))
		case "remove":
			r, err := m.UninstallHooks()
			return res(err, fmt.Sprintf("ok removed changed=%v", r.Changed))
		}
		b, _ := json.Marshal(m.HooksInfo())
		return string(b)
	case "state":
		st := m.State()
		panes := []map[string]any{}
		if l, ok := st.Layouts[st.ShownID]; ok {
			for _, p := range l.Panes {
				panes = append(panes, map[string]any{"kind": p.Kind, "cwd": p.Cwd, "focused": p.ID == l.Focused,
					"rect": []float64{p.X, p.Y, p.W, p.H}})
			}
		}
		rows := 0
		for _, s := range st.Sections {
			rows += len(s.Rows)
		}
		b, _ := json.Marshal(map[string]any{"shown": st.ShownID, "selected": st.SelectedID, "owned": st.Owned, "panes": panes,
			"rows": rows, "hooksInstalled": st.HooksInstalled, "scope": st.Query.Scope, "search": st.Query.Search,
			"groupByCwd": st.Query.GroupByCwd, "loaded": st.Loaded})
		return string(b)
	case "rows":
		var out []string
		for i, r := range m.FlatRows() {
			if i >= 40 {
				break
			}
			id8 := r.SessionID
			if len(id8) > 8 {
				id8 = id8[:8]
			}
			out = append(out, fmt.Sprintf("%s %s live=%v starred=%v %s", id8, r.State, r.IsLive, r.IsStarred, r.Name))
		}
		return strings.Join(out, "\n")
	case "quit":
		a.quitApp()
		return "ok quit"
	}
	return "unknown: " + line
}
