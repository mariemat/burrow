package model

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"burrow/desktop/internal/core"
)

type fakeTerms struct {
	mu      sync.Mutex
	started map[string]string // id -> cwd
	written map[string]string
	killed  []string
}

// jsq escapes backslashes so a Windows path can be pasted into a JSON string literal.
func jsq(s string) string { return strings.ReplaceAll(s, `\`, `\\`) }

func newFake() *fakeTerms {
	return &fakeTerms{started: map[string]string{}, written: map[string]string{}}
}
func (f *fakeTerms) Start(id, cwd string, argv, env []string, c, r int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started[id] = cwd
	return nil
}
func (f *fakeTerms) Kill(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.killed = append(f.killed, id)
	return nil
}
func (f *fakeTerms) Write(id string, d []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.written[id] += string(d)
	return nil
}
func (f *fakeTerms) URL(id string) string { return "ws://x/" + id }
func (f *fakeTerms) input(id string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.written[id]
}

const sid = "33333333-3333-4333-8333-333333333333"

type env struct {
	claude, state, proj string
	m                   *Model
	terms               *fakeTerms
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	r, err := core.Git(append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	if err != nil || r.Status != 0 {
		t.Fatalf("git %v: %v %s", args, err, r.Err)
	}
	return strings.TrimSpace(string(r.Out))
}

// newEnv builds an isolated claude dir with one past session `sid` whose transcript lives in cwd=proj.
func newEnv(t *testing.T, extraTranscript func(proj string) string, restart *env) *env {
	t.Helper()
	e := &env{}
	if restart != nil {
		e.claude, e.state, e.proj = restart.claude, restart.state, restart.proj
	} else {
		root, _ := filepath.EvalSymlinks(t.TempDir())
		e.claude, e.state, e.proj = filepath.Join(root, "claude"), filepath.Join(root, "state"), filepath.Join(root, "proj")
		os.MkdirAll(e.proj, 0o755)
		os.MkdirAll(filepath.Join(e.claude, "sessions"), 0o755)
		pd := filepath.Join(e.claude, "projects", "-proj")
		os.MkdirAll(pd, 0o755)
		body := fmt.Sprintf(`{"type":"user","message":{"role":"user","content":"hello world"},"timestamp":"2026-11-12T09:20:20.000Z","cwd":%q,"sessionId":%q}`+"\n", e.proj, sid)
		if extraTranscript != nil {
			body += extraTranscript(e.proj)
		}
		os.WriteFile(filepath.Join(pd, sid+".jsonl"), []byte(body), 0o644)
	}
	e.terms = newFake()
	e.m = New(Options{Paths: core.Paths{ClaudeDir: e.claude, AppSupportDir: e.state}, Terms: e.terms,
		ClaudeBin: "/stub/claude", Shell: []string{"sh"},
		Terminate: func(int, time.Duration) (core.TerminationOutcome, error) { return core.OutcomeAlreadyGone, nil }})
	e.m.Engine.Refresh()
	return e
}

func TestOpenPastResumesInCwdAndSplitPersistsAcrossRelaunch(t *testing.T) {
	e := newEnv(t, nil, nil)
	res, err := e.m.Open(sid)
	if err != nil || res.Action != "started" {
		t.Fatalf("%+v %v", res, err)
	}
	e.m.mu.Lock()
	l := e.m.layouts[sid]
	e.m.mu.Unlock()
	if l == nil || e.m.shownID != sid {
		t.Fatal("layout shown")
	}
	cp := l.ClaudePane()
	if e.terms.started[cp.ID] != e.proj {
		t.Fatalf("pty cwd %q", e.terms.started[cp.ID])
	}
	in := e.terms.input(cp.ID)
	if !strings.Contains(in, "/stub/claude --resume "+sid) || !strings.Contains(in, "--permission-mode auto") || !strings.HasSuffix(in, "\r") {
		t.Fatalf("launch line %q", in)
	}
	if err := e.m.SplitRight(); err != nil {
		t.Fatal(err)
	}
	if !e.m.MoveFocus("left") || e.m.CloseShell() {
		t.Fatal("focus claude, which is not closable")
	}
	e.m.Shutdown()

	// relaunch on the same state dir
	e2 := newEnv(t, nil, e)
	e2.m.refreshOnce()
	e2.m.reopenLast()
	e2.m.mu.Lock()
	l2 := e2.m.layouts[sid]
	shown := e2.m.shownID
	e2.m.mu.Unlock()
	if l2 == nil || shown != sid {
		t.Fatalf("session reopened and shown: %v %q", l2, shown)
	}
	if l2.ShellCount() != 1 || len(l2.Panes) != 2 {
		t.Fatalf("layout restored with its shell: %d panes", len(l2.Panes))
	}
	if !l2.Root.SideBySide {
		t.Fatal("split direction restored")
	}
	if !strings.Contains(e2.terms.input(l2.ClaudePane().ID), "--resume") {
		t.Fatal("claude resumed again")
	}
}

func TestMissingCwdAsksForDirectory(t *testing.T) {
	e := newEnv(t, nil, nil)
	os.RemoveAll(e.proj)
	res, _ := e.m.Open(sid)
	if res.Action != "cwdMissing" || res.Cwd != e.proj {
		t.Fatalf("%+v", res)
	}
	other := t.TempDir()
	if err := e.m.ResumeIn(sid, other); err != nil {
		t.Fatal(err)
	}
	if e.terms.started[e.m.layouts[sid].ClaudePane().ID] != other {
		t.Fatal("resumed in chosen dir")
	}
}

func TestRenameAndStarPast(t *testing.T) {
	e := newEnv(t, nil, nil)
	if err := e.m.Rename(sid, "  shiny name "); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.m.Row(sid); r.Name != "shiny name" {
		t.Fatalf("name %q", r.Name)
	}
	if on, _ := e.m.ToggleStar(sid); !on {
		t.Fatal("starred")
	}
	if got := e.m.StarredShortcuts(); len(got) != 1 {
		t.Fatal("shortcut")
	}
}

func TestDestroyWithAndWithoutWorktree(t *testing.T) {
	if _, err := os.Stat("/usr/bin/git"); err != nil {
		if _, err := core.Git("--version"); err != nil {
			t.Skip("no git")
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	var wt, base string
	mk := func(proj string) string {
		git(t, proj, "init", "-q")
		git(t, proj, "commit", "-q", "--allow-empty", "-m", "init")
		base = git(t, proj, "rev-parse", "HEAD")
		wt = filepath.Join(proj, ".claude", "worktrees", "probe")
		git(t, proj, "worktree", "add", "-q", "-b", "worktree-probe", wt)
		return `{"type":"worktree-state","worktreeSession":{"originalCwd":"` + jsq(proj) + `","worktreePath":"` + jsq(wt) +
			`","worktreeName":"probe","worktreeBranch":"worktree-probe","originalHeadCommit":"` + base + `","sessionId":"` + sid + `"}}` + "\n"
	}
	e := newEnv(t, mk, nil)
	// pending work: uncommitted file + commit
	os.WriteFile(filepath.Join(wt, "n.txt"), []byte("x"), 0o644)
	git(t, wt, "commit", "-q", "--allow-empty", "-m", "wip")
	e.m.ToggleStar(sid)

	p, err := e.m.PlanDestroy(sid)
	if err != nil || p.Worktree == nil || p.Keep != nil || !p.HasWork || p.Uncommitted != 1 || p.Commits != 1 || len(p.Items) != 2 {
		t.Fatalf("plan %+v %v", p, err)
	}

	// Destroy, Keep Worktree: transcript purged, worktree stays
	res, err := e.m.Destroy(sid, true)
	if err != nil || len(res.Errors) != 0 || res.WorktreeRemoved != "" || res.WorktreeKept != wt {
		t.Fatalf("keep: %+v %v", res, err)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Fatal("worktree must stay")
	}
	if _, err := os.Stat(filepath.Join(e.claude, "projects", "-proj", sid+".jsonl")); !os.IsNotExist(err) {
		t.Fatal("transcript purged")
	}
	if _, ok := e.m.Row(sid); ok {
		t.Fatal("row gone")
	}
	if e.m.Engine.Stars.Contains(sid) {
		t.Fatal("unstarred")
	}

	// A second session whose worktree is removed with it.
	e3 := newEnv(t, mk, nil)
	res, err = e3.m.Destroy(sid, false)
	if err != nil || len(res.Errors) != 0 || res.WorktreeRemoved != wt {
		t.Fatalf("remove: %+v %v", res, err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatal("worktree removed")
	}
	if out := git(t, e3.proj, "branch", "--list", "worktree-probe"); out != "" {
		t.Fatalf("branch deleted, got %q", out)
	}
}

func TestDestroyKeepsWorktreeUsedByOtherSession(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	var wt string
	mk := func(proj string) string {
		git(t, proj, "init", "-q")
		git(t, proj, "commit", "-q", "--allow-empty", "-m", "init")
		base := git(t, proj, "rev-parse", "HEAD")
		wt = filepath.Join(proj, "wt")
		git(t, proj, "worktree", "add", "-q", "-b", "wtb", wt)
		return `{"type":"worktree-state","worktreeSession":{"originalCwd":"` + jsq(proj) + `","worktreePath":"` + jsq(wt) +
			`","worktreeBranch":"wtb","originalHeadCommit":"` + base + `","sessionId":"` + sid + `"}}` + "\n"
	}
	e := newEnv(t, mk, nil)
	// another session works inside the worktree
	other := "44444444-4444-4444-8444-444444444444"
	os.WriteFile(filepath.Join(e.claude, "projects", "-proj", other+".jsonl"),
		[]byte(fmt.Sprintf(`{"type":"user","message":{"role":"user","content":"x"},"timestamp":"2026-11-12T09:20:20.000Z","cwd":%q,"sessionId":%q}`+"\n", wt, other)), 0o644)
	e.m.Engine.Refresh()
	p, _ := e.m.PlanDestroy(sid)
	if p.Worktree != nil || p.Keep == nil || !strings.Contains(p.Keep.Reason, "other sessions use it") {
		t.Fatalf("plan %+v", p)
	}
	res, _ := e.m.Destroy(sid, false)
	if res.WorktreeRemoved != "" || res.WorktreeKept != wt {
		t.Fatalf("%+v", res)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Fatal("kept")
	}
}

func TestDestroyOwnedStopsPanes(t *testing.T) {
	e := newEnv(t, nil, nil)
	e.m.Open(sid)
	ids := []string{}
	for id := range e.m.layouts[sid].Panes {
		ids = append(ids, id)
	}
	if _, err := e.m.Destroy(sid, false); err != nil {
		t.Fatal(err)
	}
	if len(e.terms.killed) != len(ids) || e.m.shownID != "" || len(e.m.layouts) != 0 {
		t.Fatalf("killed=%v shown=%q", e.terms.killed, e.m.shownID)
	}
}

func TestPaneExitRemovesLayout(t *testing.T) {
	e := newEnv(t, nil, nil)
	e.m.Open(sid)
	cp := e.m.layouts[sid].ClaudePane().ID
	e.m.PaneExited(cp, 0)
	if len(e.m.layouts) != 0 || e.m.shownID != "" {
		t.Fatal("last pane exit closes the layout")
	}
}

func TestQueryStatePersists(t *testing.T) {
	e := newEnv(t, nil, nil)
	e.m.SetScope("history")
	e.m.SetGroupByCwd(false)
	e.m.SetSort("name")
	e2 := newEnv(t, nil, e)
	q := e2.m.Query()
	if q.Scope != core.ScopeHistory || q.GroupByCwd || q.Sort != core.SortName {
		t.Fatalf("%+v", q)
	}
	st := e2.m.State()
	if st.Sections == nil || st.Layouts == nil || st.Owned == nil {
		t.Fatal("state slices/maps must be non-nil for JSON")
	}
}
