// Package model is the app state machine (port of AppModel.swift): query state, selection, owned
// session layouts, open/resume/import/close/destroy flows, rename, hooks and persistence. It talks to
// terminals through the Terminals interface and notifies the UI through Options.Changed, so it is
// testable without Wails or real ptys.
package model

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"burrow/desktop/internal/core"
	"burrow/desktop/internal/layout"
)

// Terminals is the pty manager as seen by the model.
type Terminals interface {
	Start(id, cwd string, argv, env []string, cols, rows int) error
	Kill(id string) error
	Write(id string, data []byte) error
	URL(id string) string
}

type TerminateFunc func(pid int, timeout time.Duration) (core.TerminationOutcome, error)

type Options struct {
	Paths      core.Paths
	Terms      Terminals
	HookBinary string   // path of burrow-hook
	ClaudeBin  string   // "claude" unless overridden (BURROW_CLAUDE_BIN)
	Shell      []string // argv of the pane shell
	Terminate  TerminateFunc
	// Callbacks (all optional, may be called from any goroutine; they must not call back into the Model).
	Changed func()
	Alert   func(title, message string)
	Focus   func(target string) // "terminal" | "search" | "list"
	Quit    func()
}

type settings struct {
	Scope          core.SessionScope  `json:"scope"`
	Filter         core.SessionFilter `json:"filter"`
	Sort           core.SessionSort   `json:"sort"`
	GroupByCwd     bool               `json:"groupByCwd"`
	NeedsMeFirst   bool               `json:"needsMeFirst"`
	PermissionMode string             `json:"permissionMode"`
	DontAskImport  bool               `json:"dontAskImport"`
	RecentCwds     []string           `json:"recentCwds"`
}

type openEntry struct {
	ID  string `json:"id"`
	Cwd string `json:"cwd,omitempty"`
}
type openState struct {
	Open  []openEntry `json:"open"`
	Shown string      `json:"shown,omitempty"`
}

type Model struct {
	o      Options
	Engine *core.Engine

	mu          sync.Mutex
	set         settings
	search      string
	selectedID  string
	shownID     string
	status      string
	loaded      bool
	restoring   bool
	quitting    bool
	layouts     map[string]*layout.Layout
	saved       map[string]*layout.Saved
	lastOpen    map[string]bool
	lastOpenCwd map[string]string
	lastShown   string
	layoutPids  map[int]string
	paneSeq     int
	saveTimer   *time.Timer

	watcher *core.LiveSessionWatcher
	cancel  context.CancelFunc
}

func New(o Options) *Model {
	if o.ClaudeBin == "" {
		o.ClaudeBin = "claude"
	}
	if o.Terminate == nil {
		o.Terminate = func(pid int, t time.Duration) (core.TerminationOutcome, error) {
			return core.TerminateAndWait(context.Background(), pid, core.TerminateOptions{Timeout: t})
		}
	}
	m := &Model{o: o, Engine: core.NewEngine(o.Paths), layouts: map[string]*layout.Layout{}, saved: map[string]*layout.Saved{},
		lastOpen: map[string]bool{}, lastOpenCwd: map[string]string{}, layoutPids: map[int]string{},
		set: settings{Scope: core.ScopeAll, Filter: core.FilterAll, Sort: core.SortLastActivity, GroupByCwd: true, NeedsMeFirst: true,
			PermissionMode: "auto", RecentCwds: []string{}}}
	m.loadSettings()
	m.loadSavedLayouts()
	m.loadOpen()
	return m
}

func (m *Model) changed() {
	if m.o.Changed != nil {
		m.o.Changed()
	}
}
func (m *Model) alert(title, msg string) {
	slog.Warn("alert", "title", title, "message", msg)
	if m.o.Alert != nil {
		m.o.Alert(title, msg)
	}
}
func (m *Model) focus(t string) {
	if m.o.Focus != nil {
		m.o.Focus(t)
	}
}

// ---- persistence -----------------------------------------------------------------------------------

func (m *Model) stateFile(name string) string { return filepath.Join(m.o.Paths.AppSupportDir, name) }

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// File names carry a -go suffix: the Swift app's files in the same dir use another encoding.
const (
	settingsName = "ui-settings-go.json"
	layoutsName  = "layouts-go.json"
	openName     = "open-sessions-go.json"
)

func (m *Model) loadSettings() {
	d, err := os.ReadFile(m.stateFile(settingsName))
	if err != nil {
		return
	}
	s := m.set // defaults for keys missing from the file
	if json.Unmarshal(d, &s) != nil {
		return
	}
	if v, ok := core.ParseSavedSort(string(s.Sort)); ok {
		s.Sort = v
	} else {
		s.Sort = m.set.Sort
	}
	if s.RecentCwds == nil {
		s.RecentCwds = []string{}
	}
	m.set = s
}

func (m *Model) saveSettingsLocked() {
	d, _ := json.Marshal(m.set)
	if err := writeAtomic(m.stateFile(settingsName), d); err != nil {
		slog.Error("save settings", "err", err)
	}
}

func (m *Model) loadSavedLayouts() {
	d, err := os.ReadFile(m.stateFile(layoutsName))
	if err != nil {
		return
	}
	if s, err := layout.UnmarshalSaved(d); err == nil {
		m.saved = s
	}
}

func (m *Model) loadOpen() {
	d, err := os.ReadFile(m.stateFile(openName))
	if err != nil {
		return
	}
	var st openState
	if json.Unmarshal(d, &st) != nil {
		return
	}
	for _, e := range st.Open {
		m.lastOpen[e.ID] = true
		if e.Cwd != "" {
			m.lastOpenCwd[e.ID] = e.Cwd
		}
	}
	m.lastShown = st.Shown
}

// saveOpenLocked: open-sessions: what to reopen at next launch.
func (m *Model) saveOpenLocked() {
	if m.quitting || m.restoring {
		return // panes closing on quit must not erase it
	}
	st := openState{Open: []openEntry{}, Shown: m.shownID}
	for _, id := range m.ownedLocked() {
		st.Open = append(st.Open, openEntry{ID: id, Cwd: m.layouts[id].Cwd})
	}
	d, _ := json.Marshal(st)
	if err := writeAtomic(m.stateFile(openName), d); err != nil {
		slog.Error("save open", "err", err)
	}
}

func (m *Model) ownedLocked() []string {
	ids := make([]string, 0, len(m.layouts))
	for id := range m.layouts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// saveLayoutsLocked persists every owned layout that has companion shells (a lone claude pane is the default).
func (m *Model) saveLayoutsLocked() {
	for id, l := range m.layouts {
		if l.ShellCount() > 0 {
			m.saved[id] = l.Serialize()
		} else {
			delete(m.saved, id)
		}
	}
	d, err := layout.MarshalSaved(m.saved)
	if err == nil {
		err = writeAtomic(m.stateFile(layoutsName), d)
	}
	if err != nil {
		slog.Error("save layouts", "err", err)
	}
}

// layoutChanged debounces a layout save (0.5s) and tells the UI.
func (m *Model) layoutChangedLocked() {
	if m.saveTimer != nil {
		m.saveTimer.Stop()
	}
	m.saveTimer = time.AfterFunc(500*time.Millisecond, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if !m.quitting {
			m.saveLayoutsLocked()
		}
	})
}

// ---- lifecycle -------------------------------------------------------------------------------------

// Start begins watching live sessions and refreshing history/hook state, then reopens last run's sessions.
func (m *Model) Start(ctx context.Context) {
	ctx, m.cancel = context.WithCancel(ctx)
	m.watcher = m.Engine.WatchLive()
	m.watcher.Start()
	go func() {
		for range m.watcher.Updates() {
			m.refresh()
		}
	}()
	go func() {
		m.refresh()
		m.reopenLast()
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				m.refresh()
			}
		}
	}()
}

// refresh reloads engine data; it is what a live update or the timer triggers.
func (m *Model) refresh() {
	m.Engine.Refresh()
	m.followIDChanges()
	m.mu.Lock()
	m.loaded = true
	m.mu.Unlock()
	m.changed()
}

// followIDChanges: `/clear` keeps the Claude process but switches it to a new sessionId; follow the pid so the
// pane's row tracks the conversation it actually shows.
func (m *Model) followIDChanges() {
	rows := m.Engine.AllRows()
	m.mu.Lock()
	defer m.mu.Unlock()
	pids := map[int]bool{}
	live := []core.LiveSession{}
	for _, r := range rows {
		if r.Live != nil {
			pids[r.Live.Pid] = true
			live = append(live, *r.Live)
		}
	}
	for pid, id := range m.layoutPids {
		if !pids[pid] || m.layouts[id] == nil {
			delete(m.layoutPids, pid)
		}
	}
	for _, l := range live {
		if m.layouts[l.SessionID] != nil {
			m.layoutPids[l.Pid] = l.SessionID
			continue
		}
		old, ok := m.layoutPids[l.Pid]
		if !ok || m.layouts[old] == nil {
			continue
		}
		lay := m.layouts[old]
		delete(m.layouts, old)
		lay.SessionID = l.SessionID
		m.layouts[l.SessionID] = lay
		if s, ok := m.saved[old]; ok {
			delete(m.saved, old)
			m.saved[l.SessionID] = s
		}
		if m.lastOpen[old] {
			delete(m.lastOpen, old)
			m.lastOpen[l.SessionID] = true
		}
		m.layoutPids[l.Pid] = l.SessionID
		if m.shownID == old {
			m.shownID = l.SessionID
		}
		if m.selectedID == old {
			m.selectedID = l.SessionID
		}
		m.saveOpenLocked()
		m.saveLayoutsLocked()
	}
}

// reopenLast resumes, here, the sessions that were open when burrow last quit. Sessions running elsewhere now
// (resuming would run the conversation twice) and ones whose directory is gone are skipped.
func (m *Model) reopenLast() {
	m.mu.Lock()
	if len(m.lastOpen) == 0 {
		m.mu.Unlock()
		return
	}
	m.restoring = true
	ids := make([]string, 0, len(m.lastOpen))
	for id := range m.lastOpen {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	sort.Strings(ids)
	rows := map[string]core.SessionRow{}
	for _, r := range m.Engine.AllRows() {
		rows[r.SessionID] = r
	}
	for _, id := range ids {
		m.mu.Lock()
		cwd := m.lastOpenCwd[id]
		_, have := m.layouts[id]
		m.mu.Unlock()
		r, known := rows[id]
		if cwd == "" && known {
			cwd = r.Cwd
		}
		if have || (known && r.IsLive) || cwd == "" || !core.DirExists(cwd) {
			continue
		}
		if err := m.startClaude(id, cwd, true, false); err != nil {
			slog.Error("reopen", "id", id, "err", err)
			continue
		}
		m.mu.Lock()
		delete(m.lastOpen, id)
		m.mu.Unlock()
	}
	m.mu.Lock()
	m.restoring = false
	if m.lastShown != "" && m.layouts[m.lastShown] != nil {
		m.selectedID = m.lastShown
		m.showLayoutLocked(m.lastShown)
	}
	m.saveOpenLocked()
	m.mu.Unlock()
	m.changed()
}

// Shutdown persists state and stops watching. Pane processes end with the pty manager's Close.
func (m *Model) Shutdown() {
	m.mu.Lock()
	m.quitting = true
	if m.saveTimer != nil {
		m.saveTimer.Stop()
	}
	m.saveLayoutsLocked()
	m.mu.Unlock()
	if m.cancel != nil {
		m.cancel()
	}
	if m.watcher != nil {
		m.watcher.Stop()
	}
}

// ---- query state -----------------------------------------------------------------------------------

func (m *Model) queryLocked() core.SessionQuery {
	keep := []string{}
	for id := range m.lastOpen {
		keep = append(keep, id)
	}
	sort.Strings(keep)
	return core.SessionQuery{Scope: m.set.Scope, Filter: m.set.Filter, Sort: m.set.Sort, Search: m.search,
		GroupByCwd: m.set.GroupByCwd, NeedsMeFirst: m.set.NeedsMeFirst, KeepInLive: keep}
}

func (m *Model) Query() core.SessionQuery {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.queryLocked()
}

func (m *Model) update(f func()) {
	m.mu.Lock()
	f()
	m.saveSettingsLocked()
	m.mu.Unlock()
	m.changed()
}

func (m *Model) SetSearch(s string) { m.mu.Lock(); m.search = s; m.mu.Unlock(); m.changed() }
func (m *Model) SetScope(s string) {
	v := core.SessionScope(s)
	if v != core.ScopeLive && v != core.ScopeHistory {
		v = core.ScopeAll
	}
	m.update(func() { m.set.Scope = v })
}
func (m *Model) SetFilter(s string) {
	v := core.SessionFilter(s)
	switch v {
	case core.FilterStarred, core.FilterWorking, core.FilterNeedsApproval, core.FilterDone:
	default:
		v = core.FilterAll
	}
	m.update(func() { m.set.Filter = v })
}
func (m *Model) SetSort(s string) {
	v, ok := core.ParseSavedSort(s)
	if !ok {
		v = core.SortLastActivity
	}
	m.update(func() { m.set.Sort = v })
}
func (m *Model) SetGroupByCwd(b bool)   { m.update(func() { m.set.GroupByCwd = b }) }
func (m *Model) SetNeedsMeFirst(b bool) { m.update(func() { m.set.NeedsMeFirst = b }) }
func (m *Model) SetPermissionMode(s string) {
	m.update(func() { m.set.PermissionMode = s })
}

// ---- selection / showing ---------------------------------------------------------------------------

func (m *Model) Row(id string) (core.SessionRow, bool) {
	if id == "" {
		return core.SessionRow{}, false
	}
	return m.Engine.Row(id)
}

// FlatRows are the rows of the current query in display order.
func (m *Model) FlatRows() []core.SessionRow {
	return m.Engine.FlatRows(m.Query())
}

// StarredShortcuts: starred sessions in the order of the current sort (for the number shortcuts).
func (m *Model) StarredShortcuts() []core.SessionRow {
	q := m.Query()
	q.Scope, q.Filter, q.Search = core.ScopeAll, core.FilterAll, ""
	for _, s := range m.Engine.Sections(q) {
		if s.Kind == core.SectionStarred {
			if len(s.Rows) > 9 {
				return s.Rows[:9]
			}
			return s.Rows
		}
	}
	return []core.SessionRow{}
}

func (m *Model) OpenStarred(n int) error {
	s := m.StarredShortcuts()
	if n < 1 || n > len(s) {
		return fmt.Errorf("no starred session %d", n)
	}
	m.mu.Lock()
	m.selectedID = s[n-1].SessionID
	m.mu.Unlock()
	_, err := m.Open(s[n-1].SessionID)
	return err
}

func (m *Model) MoveSelection(delta int) {
	rows := m.FlatRows()
	if len(rows) == 0 {
		return
	}
	m.mu.Lock()
	cur := m.selectedID
	m.mu.Unlock()
	idx := -1
	for i, r := range rows {
		if r.SessionID == cur {
			idx = i
		}
	}
	ni := len(rows) - 1
	if delta > 0 {
		ni = 0
	}
	if idx >= 0 {
		ni = max(0, min(len(rows)-1, idx+delta))
	}
	m.Select(rows[ni].SessionID, true)
}

// Select a row; if burrow owns it, swap its layout in immediately.
func (m *Model) Select(id string, show bool) {
	m.mu.Lock()
	m.selectedID = id
	if show {
		if m.layouts[id] != nil {
			m.showLayoutLocked(id)
		} else {
			m.showPlaceholderLocked()
		}
	}
	m.mu.Unlock()
	m.changed()
}

func (m *Model) showLayoutLocked(id string) {
	if m.layouts[id] == nil {
		return
	}
	m.shownID = id
	m.saveOpenLocked()
	defer m.focus("terminal")
}

func (m *Model) showPlaceholderLocked() {
	m.shownID = ""
	m.saveOpenLocked()
}

func (m *Model) ShowPlaceholder() { m.mu.Lock(); m.showPlaceholderLocked(); m.mu.Unlock(); m.changed() }

// ---- opening sessions ------------------------------------------------------------------------------

// OpenResult tells the UI what happened or which question it must ask.
type OpenResult struct {
	Action string           `json:"action"` // shown | started | importing | confirmImport | cwdMissing | none
	Plan   *core.ImportPlan `json:"plan,omitempty"`
	Name   string           `json:"name,omitempty"`
	Cwd    string           `json:"cwd,omitempty"` // cwdMissing: the missing directory
}

// Open: owned sessions are shown; live ones elsewhere ask to be moved into burrow; past ones are resumed.
func (m *Model) Open(id string) (OpenResult, error) {
	row, ok := m.Row(id)
	m.mu.Lock()
	m.selectedID = id
	if m.layouts[id] != nil {
		m.showLayoutLocked(id)
		m.mu.Unlock()
		m.changed()
		return OpenResult{Action: "shown"}, nil
	}
	dontAsk := m.set.DontAskImport
	m.mu.Unlock()
	if !ok {
		return OpenResult{Action: "none"}, fmt.Errorf("no such session %s", id)
	}
	if row.IsLive && row.Pid != 0 {
		plan := core.PlanImport(row, 0, nil)
		if plan == nil {
			return OpenResult{Action: "none"}, nil
		}
		if dontAsk && !plan.Risky && plan.CwdExists {
			go func() { _ = m.PerformImport(id, "", false) }()
			return OpenResult{Action: "importing"}, nil
		}
		return OpenResult{Action: "confirmImport", Plan: plan, Name: row.Name}, nil
	}
	p := core.PlanPast(row, nil)
	if p.Kind == "ready" {
		return OpenResult{Action: "started"}, m.startClaude(id, p.Resume.Cwd, true, true)
	}
	return OpenResult{Action: "cwdMissing", Name: row.Name, Cwd: p.Cwd}, nil
}

// ResumeIn resumes a past session in a user-chosen directory (after cwdMissing).
func (m *Model) ResumeIn(id, cwd string) error {
	if !core.DirExists(cwd) {
		return fmt.Errorf("directory %s does not exist", cwd)
	}
	m.mu.Lock()
	m.selectedID = id
	m.mu.Unlock()
	return m.startClaude(id, cwd, true, true)
}

// PerformImport closes a session in its old terminal and reopens it here. cwd overrides a missing directory.
func (m *Model) PerformImport(id, cwd string, dontAsk bool) error {
	row, ok := m.Row(id)
	if !ok {
		return fmt.Errorf("no such session %s", id)
	}
	plan := core.PlanImport(row, 0, nil)
	if plan == nil {
		return errors.New("session is not live")
	}
	dir := plan.Cwd
	if !plan.CwdExists {
		if cwd == "" || !core.DirExists(cwd) {
			return errors.New("directory no longer exists: choose another")
		}
		dir = cwd
	}
	if dontAsk && !plan.Risky {
		m.update(func() { m.set.DontAskImport = true })
	}
	m.setStatus("Closing session in its old terminal…")
	out, err := m.o.Terminate(plan.Pid, time.Duration(plan.SigtermTimeout*float64(time.Second)))
	m.setStatus("")
	if err != nil || out == core.OutcomeFailed {
		m.alert("Could not close the old session", fmt.Sprintf("kill failed (%v). Session was not moved.", err))
		return fmt.Errorf("terminate: %v", err)
	}
	return m.startClaude(id, dir, true, true)
}

func (m *Model) setStatus(s string) { m.mu.Lock(); m.status = s; m.mu.Unlock(); m.changed() }

func shQ(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// claudeLine is the line typed into the pane's shell to start Claude.
func (m *Model) claudeLine(id, cwd string, resume bool) string {
	mode := m.set.PermissionMode
	cmd := core.ResumeIn(id, cwd)
	cmd.Executable = m.o.ClaudeBin
	if !resume {
		cmd.Arguments = []string{"--session-id", id}
	}
	if mode != "" {
		cmd.Arguments = append(cmd.Arguments, "--permission-mode", mode)
	}
	return cmd.LaunchLine()
}

func (m *Model) newPaneIDLocked() string { m.paneSeq++; return fmt.Sprintf("pane-%d", m.paneSeq) }

func (m *Model) paneEnv(kind layout.Kind) []string {
	return append(os.Environ(), "BURROW=1", "BURROW_PANE="+string(kind))
}

// startPane starts the process of a layout pane (a login shell; claude panes then get their launch line typed in).
func (m *Model) startPane(p *layout.Pane, input string) error {
	if err := m.o.Terms.Start(p.ID, p.Cwd, m.o.Shell, m.paneEnv(p.Kind), 80, 24); err != nil {
		return err
	}
	if input != "" {
		return m.o.Terms.Write(p.ID, []byte(input+"\r"))
	}
	return nil
}

// startClaude starts (or restores) a layout for a session with a claude terminal and shows it.
func (m *Model) startClaude(id, cwd string, resume, show bool) error {
	m.mu.Lock()
	input := m.claudeLine(id, cwd, resume)
	l := layout.New(id, cwd)
	if sv := m.saved[id]; sv != nil {
		l.Restore(sv, func(layout.Kind) string { return m.newPaneIDLocked() }, nil)
	} else {
		l.SetupSingle(m.newPaneIDLocked())
	}
	var started []string
	var err error
	for _, pid := range l.Leaves() {
		p := l.Panes[pid]
		in := ""
		if p.Kind == layout.Claude {
			in = input
		}
		if err = m.startPane(p, in); err != nil {
			break
		}
		started = append(started, pid)
	}
	if err != nil {
		for _, pid := range started {
			_ = m.o.Terms.Kill(pid)
		}
		m.mu.Unlock()
		m.alert("Could not start the terminal", err.Error())
		return err
	}
	m.layouts[id] = l
	m.rememberCwdLocked(cwd)
	m.saveOpenLocked()
	if show {
		m.showLayoutLocked(id)
	}
	m.layoutChangedLocked()
	m.mu.Unlock()
	m.changed()
	return nil
}

func (m *Model) rememberCwdLocked(cwd string) {
	l := []string{cwd}
	for _, c := range m.set.RecentCwds {
		if c != cwd {
			l = append(l, c)
		}
	}
	if len(l) > 12 {
		l = l[:12]
	}
	m.set.RecentCwds = l
	m.saveSettingsLocked()
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// NewSession starts a fresh Claude session in cwd and returns its id.
func (m *Model) NewSession(cwd string) (string, error) {
	if !core.DirExists(cwd) {
		return "", fmt.Errorf("directory %q does not exist", cwd)
	}
	id := newUUID()
	m.mu.Lock()
	m.selectedID = id
	m.mu.Unlock()
	return id, m.startClaude(id, cwd, false, true)
}

// ---- close / stop / destroy ------------------------------------------------------------------------

func (m *Model) CanClose(row core.SessionRow) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.canCloseLocked(row)
}
func (m *Model) canCloseLocked(row core.SessionRow) bool {
	return row.IsLive || m.layouts[row.SessionID] != nil || m.lastOpen[row.SessionID]
}

// CloseSession stops the session (Claude and its shells); it stays in History and can be resumed.
// The UI asks for confirmation first when it is working or runs elsewhere.
func (m *Model) CloseSession(id string) error {
	row, ok := m.Row(id)
	if !ok {
		return fmt.Errorf("no such session %s", id)
	}
	m.stop(row)
	m.changed()
	return nil
}

// stop closes the panes and makes sure Claude is gone (no prompt).
func (m *Model) stop(row core.SessionRow) {
	id := row.SessionID
	m.mu.Lock()
	if l := m.layouts[id]; l != nil {
		for pid := range l.Panes {
			_ = m.o.Terms.Kill(pid)
		}
		delete(m.layouts, id)
		delete(m.saved, id)
		if m.shownID == id {
			m.showPlaceholderLocked()
		}
		m.saveOpenLocked()
		m.saveLayoutsLocked()
	}
	delete(m.lastOpen, id)
	m.mu.Unlock()
	// Closing the pty sends SIGHUP; make sure Claude is really gone (and stop it if it ran elsewhere).
	if row.Pid > 0 {
		go func() { _, _ = m.o.Terminate(row.Pid, 3*time.Second) }()
	}
}

// Worktree is the worktree this session created (`claude -w`), if it is really its own and still on disk.
// keep explains why an existing one must stay (shared with other sessions, or locked by another Claude).
func (m *Model) worktreeOf(row core.SessionRow) (remove *core.SessionWorktree, keepPath, keepReason string) {
	wt := m.Engine.Worktree(row.SessionID)
	if wt == nil || !wt.Exists() {
		return nil, "", ""
	}
	if r := wt.KeepReason(row.SessionID, row.Pid, m.Engine.AllRows(), nil); r != "" {
		return nil, wt.Path, r
	}
	return wt, "", ""
}

type WorktreeInfo struct {
	Path   string `json:"path"`
	Branch string `json:"branch"`
}
type KeepInfo struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// DestroyPlan is what the confirmation modal shows.
type DestroyPlan struct {
	SessionID   string        `json:"sessionId"`
	Name        string        `json:"name"`
	Worktree    *WorktreeInfo `json:"worktree,omitempty"`
	Keep        *KeepInfo     `json:"keep,omitempty"`
	Uncommitted int           `json:"uncommitted"`
	Commits     int           `json:"commits"`
	Items       []string      `json:"items"` // up to 8 of uncommitted + commits
	More        int           `json:"more"`
	HasWork     bool          `json:"hasWork"` // offers "Destroy, Keep Worktree"
}

func (m *Model) PlanDestroy(id string) (DestroyPlan, error) {
	row, ok := m.Row(id)
	if !ok {
		return DestroyPlan{}, fmt.Errorf("no such session %s", id)
	}
	wt, keepPath, keepReason := m.worktreeOf(row)
	p := DestroyPlan{SessionID: id, Name: row.Name, Items: []string{}}
	if keepReason != "" {
		p.Keep = &KeepInfo{Path: keepPath, Reason: keepReason}
	}
	if wt != nil {
		p.Worktree = &WorktreeInfo{Path: wt.Path, Branch: wt.Branch}
		w := wt.PendingWork()
		p.Uncommitted, p.Commits = len(w.Uncommitted), len(w.Commits)
		p.HasWork = !w.IsEmpty()
		all := append(append([]string{}, w.Uncommitted...), w.Commits...)
		if len(all) > 8 {
			p.More = len(all) - 8
			all = all[:8]
		}
		p.Items = all
	}
	return p, nil
}

// DestroyResult reports what happened; Errors is non-empty when parts of the data could not be deleted.
type DestroyResult struct {
	WorktreeRemoved string   `json:"worktreeRemoved"`
	WorktreeKept    string   `json:"worktreeKept"`
	Errors          []string `json:"errors"`
}

// Destroy stops the session and deletes its transcript and everything else Claude kept: it can't be resumed
// afterwards. The session's own worktree is removed only if Worktree(id) is non-nil and KeepReason is empty,
// and keepWorktree is false. Order: terminate Claude and wait (it could write the transcript back on its way
// out and holds the worktree lock), remove the worktree, purge, refresh.
func (m *Model) Destroy(id string, keepWorktree bool) (DestroyResult, error) {
	res := DestroyResult{Errors: []string{}}
	row, ok := m.Row(id)
	if !ok {
		return res, fmt.Errorf("no such session %s", id)
	}
	wt, keepPath, _ := m.worktreeOf(row)
	if keepWorktree {
		if wt != nil {
			res.WorktreeKept = wt.Path
		}
		wt = nil
	} else if keepPath != "" {
		res.WorktreeKept = keepPath
	}
	if m.CanClose(row) {
		m.stop(row)
	}
	if m.Engine.Stars.Contains(id) {
		_, _ = m.Engine.ToggleStar(id)
	}
	m.mu.Lock()
	if m.selectedID == id {
		m.selectedID = ""
	}
	m.mu.Unlock()
	if row.Pid > 0 {
		_, _ = m.o.Terminate(row.Pid, 3*time.Second)
	}
	if wt != nil {
		if err := wt.Remove(); err != nil {
			res.Errors = append(res.Errors, err.Error())
		} else {
			res.WorktreeRemoved = wt.Path
		}
	}
	if _, err := m.Engine.Purge(id); err != nil { // refreshes
		res.Errors = append(res.Errors, err.Error())
	}
	if row.History != nil {
		m.Engine.Index.NoteRenamed(row.History.Path)
	}
	m.Engine.Refresh()
	if len(res.Errors) > 0 {
		m.alert("Couldn’t delete all of the session’s data", strings.Join(res.Errors, "\n"))
	}
	m.changed()
	return res, nil
}

// ---- stars / rename --------------------------------------------------------------------------------

func (m *Model) ToggleStar(id string) (bool, error) {
	on, err := m.Engine.ToggleStar(id)
	m.changed()
	return on, err
}

func (m *Model) ToggleStarSelected() {
	m.mu.Lock()
	id := m.selectedID
	m.mu.Unlock()
	if id != "" {
		_, _ = m.ToggleStar(id)
	}
}

// Rename: an empty or unchanged name does nothing. A live session running in burrow gets the rename command
// typed into its Claude pane; otherwise the custom title is appended to its transcript.
func (m *Model) Rename(id, name string) error {
	name = strings.TrimSpace(name)
	row, ok := m.Row(id)
	if name == "" || !ok || name == row.Name {
		return nil
	}
	m.mu.Lock()
	var claude *layout.Pane
	if l := m.layouts[id]; l != nil {
		claude = l.ClaudePane()
	}
	m.mu.Unlock()
	if row.IsLive && claude != nil {
		cmd, err := m.Engine.Rename(id, name)
		if err != nil {
			return err
		}
		if err := m.o.Terms.Write(claude.ID, []byte(cmd)); err != nil {
			return err
		}
		time.AfterFunc(250*time.Millisecond, func() { _ = m.o.Terms.Write(claude.ID, []byte("\r")) })
		return nil
	}
	if row.History == nil {
		return errors.New("no transcript was found, and it isn't running in burrow")
	}
	if err := core.AppendCustomTitle(row.History.Path, id, name); err != nil {
		return err
	}
	m.Engine.Index.NoteRenamed(row.History.Path)
	m.Engine.Refresh()
	m.changed()
	return nil
}

// ---- panes -----------------------------------------------------------------------------------------

func (m *Model) currentLocked() *layout.Layout {
	if m.shownID == "" {
		return nil
	}
	return m.layouts[m.shownID]
}

func (m *Model) HasLayout() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.currentLocked() != nil }

func (m *Model) Split(sideBySide bool) error {
	m.mu.Lock()
	l := m.currentLocked()
	if l == nil {
		m.mu.Unlock()
		return errors.New("no session shown")
	}
	id := m.newPaneIDLocked()
	p := l.Split(sideBySide, id)
	if p == nil {
		m.mu.Unlock()
		return errors.New("split failed")
	}
	if err := m.startPane(p, ""); err != nil {
		l.RemovePane(id)
		m.mu.Unlock()
		m.alert("Could not start the shell", err.Error())
		return err
	}
	m.layoutChangedLocked()
	m.mu.Unlock()
	m.focus("terminal")
	m.changed()
	return nil
}
func (m *Model) SplitRight() error { return m.Split(true) }
func (m *Model) SplitDown() error  { return m.Split(false) }

// CloseShell closes the focused pane if it is a shell (never the Claude pane).
func (m *Model) CloseShell() bool {
	m.mu.Lock()
	l := m.currentLocked()
	if l == nil {
		m.mu.Unlock()
		return false
	}
	id, ok := l.CloseFocusedShell()
	if ok {
		_ = m.o.Terms.Kill(id)
		m.layoutChangedLocked()
	}
	m.mu.Unlock()
	if ok {
		m.focus("terminal")
		m.changed()
	}
	return ok
}

func (m *Model) MoveFocus(d string) bool {
	m.mu.Lock()
	l := m.currentLocked()
	ok := false
	if l != nil {
		_, ok = l.MoveFocus(layout.Direction(d))
	}
	m.mu.Unlock()
	if ok {
		m.focus("terminal")
		m.changed()
	}
	return ok
}

// FocusPane records a click into a pane.
func (m *Model) FocusPane(sessionID, paneID string) {
	m.mu.Lock()
	ok := false
	if l := m.layouts[sessionID]; l != nil {
		ok = l.Focus(paneID)
	}
	m.mu.Unlock()
	if ok {
		m.changed()
	}
}

func (m *Model) SetRatio(sessionID string, node int, ratio float64) {
	m.mu.Lock()
	ok := false
	if l := m.layouts[sessionID]; l != nil {
		ok = l.SetRatio(node, ratio)
		m.layoutChangedLocked()
	}
	m.mu.Unlock()
	if ok {
		m.changed()
	}
}

// PaneExited is the pty manager's exit callback: drop the pane (and the layout when it was the last).
func (m *Model) PaneExited(paneID string, code int) {
	m.mu.Lock()
	if m.quitting {
		m.mu.Unlock()
		return
	}
	for id, l := range m.layouts {
		p := l.Panes[paneID]
		if p == nil {
			continue
		}
		if l.RemovePane(paneID) {
			delete(m.layouts, id)
			delete(m.saved, id)
			if m.shownID == id {
				m.showPlaceholderLocked()
			}
			m.saveOpenLocked()
			m.saveLayoutsLocked()
		} else {
			m.layoutChangedLocked()
		}
		break
	}
	m.mu.Unlock()
	m.changed()
}

// TypeText types text into the focused pane of the shown layout (claudeOnly: its Claude pane).
func (m *Model) TypeText(text string, claudeOnly bool) error {
	m.mu.Lock()
	l := m.currentLocked()
	var p *layout.Pane
	if l != nil {
		if claudeOnly {
			p = l.ClaudePane()
		} else {
			p = l.FocusedPane()
		}
	}
	m.mu.Unlock()
	if p == nil {
		return errors.New("no pane")
	}
	return m.o.Terms.Write(p.ID, []byte(text))
}

func (m *Model) PressReturn() error { return m.TypeText("\r", false) }

// ---- directories -----------------------------------------------------------------------------------

func (m *Model) RecentCwds() []string {
	m.mu.Lock()
	manual := append([]string{}, m.set.RecentCwds...)
	m.mu.Unlock()
	rows := m.Engine.AllRows()
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].LastActivity.After(rows[j].LastActivity) })
	seen, out := map[string]bool{}, []string{}
	cands := manual
	for _, r := range rows {
		if r.Cwd != "" {
			cands = append(cands, r.Cwd)
		}
	}
	for _, c := range cands {
		if !seen[c] && core.DirExists(c) {
			seen[c] = true
			out = append(out, c)
			if len(out) >= 8 {
				break
			}
		}
	}
	return out
}

// DefaultNewCwd: cwd of the selected row (default for New Session), else the shown layout's, else home.
func (m *Model) DefaultNewCwd() string {
	m.mu.Lock()
	sel := m.selectedID
	var lc string
	if l := m.currentLocked(); l != nil {
		lc = l.Cwd
	}
	m.mu.Unlock()
	if r, ok := m.Row(sel); ok && r.Cwd != "" && core.DirExists(r.Cwd) {
		return r.Cwd
	}
	if lc != "" {
		return lc
	}
	h, _ := os.UserHomeDir()
	return h
}

// ---- hooks -----------------------------------------------------------------------------------------

type HooksInfo struct {
	Installed    bool   `json:"installed"`
	SettingsFile string `json:"settingsFile"`
	HookBinary   string `json:"hookBinary"`
	BinaryExists bool   `json:"binaryExists"`
}

func (m *Model) HooksInfo() HooksInfo {
	inst := m.Engine.HookInstaller(m.o.HookBinary)
	st, err := os.Stat(m.o.HookBinary)
	return HooksInfo{Installed: inst.IsInstalled(), SettingsFile: m.o.Paths.SettingsFile(), HookBinary: m.o.HookBinary,
		BinaryExists: err == nil && !st.IsDir()}
}

func (m *Model) InstallHooks() (core.InstallResult, error) {
	if !m.HooksInfo().BinaryExists {
		return core.InstallResult{}, fmt.Errorf("burrow-hook not found at %s", m.o.HookBinary)
	}
	r, err := m.Engine.HookInstaller(m.o.HookBinary).Install()
	m.changed()
	return r, err
}

func (m *Model) UninstallHooks() (core.InstallResult, error) {
	r, err := m.Engine.HookInstaller(m.o.HookBinary).Uninstall()
	m.changed()
	return r, err
}

// ---- UI snapshot -----------------------------------------------------------------------------------

type PaneDTO struct {
	ID    string      `json:"id"`
	Kind  layout.Kind `json:"kind"`
	Cwd   string      `json:"cwd"`
	WsURL string      `json:"wsUrl"`
	X     float64     `json:"x"`
	Y     float64     `json:"y"`
	W     float64     `json:"w"`
	H     float64     `json:"h"`
}
type DividerDTO struct {
	Node       int     `json:"node"`
	SideBySide bool    `json:"sideBySide"`
	Ratio      float64 `json:"ratio"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	W          float64 `json:"w"`
	H          float64 `json:"h"`
}
type LayoutDTO struct {
	SessionID string       `json:"sessionId"`
	Cwd       string       `json:"cwd"`
	Focused   string       `json:"focused"`
	Panes     []PaneDTO    `json:"panes"`
	Dividers  []DividerDTO `json:"dividers"`
}

type UIState struct {
	Loaded         bool                  `json:"loaded"`
	Query          core.SessionQuery     `json:"query"`
	Sections       []core.SessionSection `json:"sections"`
	SelectedID     string                `json:"selectedId"`
	ShownID        string                `json:"shownId"`
	Owned          []string              `json:"owned"`
	Layouts        map[string]LayoutDTO  `json:"layouts"`
	StarredCount   int                   `json:"starredCount"`
	Status         string                `json:"status"`
	HooksInstalled bool                  `json:"hooksInstalled"`
	PermissionMode string                `json:"permissionMode"`
	DontAskImport  bool                  `json:"dontAskImport"`
}

func (m *Model) State() UIState {
	secs := m.Engine.Sections(m.Query())
	if secs == nil {
		secs = []core.SessionSection{}
	}
	starred := len(m.StarredShortcuts())
	hooks := m.Engine.HookInstaller(m.o.HookBinary).IsInstalled()
	m.mu.Lock()
	defer m.mu.Unlock()
	st := UIState{Loaded: m.loaded, Query: m.queryLocked(), Sections: secs, SelectedID: m.selectedID, ShownID: m.shownID,
		Owned: m.ownedLocked(), Layouts: map[string]LayoutDTO{}, StarredCount: starred, Status: m.status,
		HooksInstalled: hooks, PermissionMode: m.set.PermissionMode, DontAskImport: m.set.DontAskImport}
	for id, l := range m.layouts {
		dto := LayoutDTO{SessionID: id, Cwd: l.Cwd, Focused: "", Panes: []PaneDTO{}, Dividers: []DividerDTO{}}
		if fp := l.FocusedPane(); fp != nil {
			dto.Focused = fp.ID
		}
		panes, divs := l.Geometry()
		for _, pr := range panes {
			p := l.Panes[pr.ID]
			dto.Panes = append(dto.Panes, PaneDTO{ID: p.ID, Kind: p.Kind, Cwd: p.Cwd, WsURL: m.o.Terms.URL(p.ID),
				X: pr.X, Y: pr.Y, W: pr.W, H: pr.H})
		}
		for _, d := range divs {
			dto.Dividers = append(dto.Dividers, DividerDTO{Node: d.Node, SideBySide: d.SideBySide, Ratio: d.Ratio,
				X: d.X, Y: d.Y, W: d.W, H: d.H})
		}
		st.Layouts[id] = dto
	}
	return st
}

// Paths exposes the isolated/real dirs in use (for the About dialog and logs).
func (m *Model) Paths() core.Paths { return m.o.Paths }

// refreshOnce is refresh without notifying (used by tests and at startup).
func (m *Model) refreshOnce() { m.refresh() }
