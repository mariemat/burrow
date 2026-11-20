package core

import (
	"sync"
	"time"
)

// Engine is the facade the UI layer calls: it owns the history index, star store and hook tracker,
// and merges them into a SessionStore on Refresh. Safe for concurrent use.
type Engine struct {
	Paths Paths
	Index *HistoryIndex
	Stars *StarStore

	mu      sync.Mutex
	tracker *HookStateTracker
	store   SessionStore
}

func NewEngine(p Paths) *Engine {
	return &Engine{Paths: p, Index: NewHistoryIndex(p.ProjectsDir(), p.HistoryCache()), Stars: NewStarStore(p.StarsFile()),
		tracker: NewHookStateTracker(), store: SessionStore{Live: []LiveSession{}, History: []HistoryEntry{}}}
}

// Refresh re-reads live sessions, hook events and transcripts, then rebuilds the merged store.
func (e *Engine) Refresh() RefreshStats {
	stats := e.Index.Refresh()
	live := ReadLiveSessions(e.Paths.SessionsDir(), nil)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tracker.Poll(e.Paths.EventsFile())
	e.store.Live, e.store.History = live, e.Index.Entries()
	e.store.HookStates, e.store.HookModes = cloneMap(e.tracker.States), cloneMap(e.tracker.Modes)
	stars := map[string]bool{}
	for _, id := range e.Stars.IDs() {
		stars[id] = true
	}
	e.store.Stars = stars
	return stats
}

func cloneMap[V any](m map[string]V) map[string]V {
	out := make(map[string]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// SetScreenMode records the permission mode read from a hosted terminal's footer (ParseFooterMode).
func (e *Engine) SetScreenMode(sessionID, mode string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.store.ScreenModes == nil {
		e.store.ScreenModes = map[string]string{}
	}
	if mode == "" {
		delete(e.store.ScreenModes, sessionID)
	} else {
		e.store.ScreenModes[sessionID] = mode
	}
}

func (e *Engine) snapshot() SessionStore {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.store
	s.ScreenModes = cloneMap(e.store.ScreenModes)
	return s
}

func (e *Engine) Sections(q SessionQuery) []SessionSection { return e.snapshot().Sections(q) }
func (e *Engine) FlatRows(q SessionQuery) []SessionRow     { return e.snapshot().FlatRows(q) }
func (e *Engine) AllRows() []SessionRow                    { return e.snapshot().AllRows() }
func (e *Engine) StarredShortcuts(limit int) []SessionRow {
	return e.snapshot().StarredShortcuts(limit)
}

func (e *Engine) Row(sessionID string) (SessionRow, bool) {
	for _, r := range e.AllRows() {
		if r.SessionID == sessionID {
			return r, true
		}
	}
	return SessionRow{}, false
}

func (e *Engine) ToggleStar(sessionID string) (bool, error) {
	on, err := e.Stars.Toggle(sessionID)
	e.mu.Lock()
	e.store.Stars = map[string]bool{}
	for _, id := range e.Stars.IDs() {
		e.store.Stars[id] = true
	}
	e.mu.Unlock()
	return on, err
}

// Rename: for a live session it returns the text to type into its terminal (then Enter);
// for a past one it appends the custom-title record to the transcript and returns "".
func (e *Engine) Rename(sessionID, name string) (liveCommand string, err error) {
	r, ok := e.Row(sessionID)
	if r.IsLive {
		return LiveRenameCommand(name)
	}
	if !ok || r.History == nil {
		return "", ErrTranscriptMissing
	}
	if err := AppendCustomTitle(r.History.Path, sessionID, name); err != nil {
		return "", err
	}
	e.Index.NoteRenamed(r.History.Path)
	return "", nil
}

// Purge removes every trace of the session under the claude dir and refreshes.
func (e *Engine) Purge(sessionID string) ([]string, error) {
	removed, err := PurgeSession(sessionID, e.Paths.ClaudeDir)
	e.Refresh()
	return removed, err
}

// Worktree returns the session's `claude -w` worktree, or nil.
func (e *Engine) Worktree(sessionID string) *SessionWorktree {
	r, ok := e.Row(sessionID)
	if !ok || r.History == nil {
		return nil
	}
	return ReadSessionWorktree(r.History.Path, sessionID)
}

// HookInstaller targets settings.json (honouring BURROW_SETTINGS_FILE) for the given burrow-hook binary.
func (e *Engine) HookInstaller(hookBinary string) HookInstaller {
	return NewHookInstaller(e.Paths.SettingsFile(), hookBinary)
}

// WatchLive creates (but does not start) a watcher on the sessions dir.
func (e *Engine) WatchLive() *LiveSessionWatcher {
	return NewLiveSessionWatcher(e.Paths.SessionsDir(), 3*time.Second, nil)
}
