package core

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"burrow/desktop/internal/platform"
)

func TestRenameShapes(t *testing.T) {
	for in, want := range map[string]string{"  my\nname ": "/rename my name", "x": "/rename x"} {
		if got, err := LiveRenameCommand(in); err != nil || got != want {
			t.Errorf("%q -> %q,%v", in, got, err)
		}
	}
	if _, err := LiveRenameCommand("  "); !errors.Is(err, ErrEmptyName) {
		t.Errorf("want ErrEmptyName, got %v", err)
	}
	f := filepath.Join(t.TempDir(), "t.jsonl")
	writeFile(t, f, `{"type":"user"}`) // no trailing newline
	if err := AppendCustomTitle(f, "sid", `a "q" b/c`); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(readFile(t, f)), "\n"), "\n")
	if len(lines) != 2 || lines[1] != `{"type":"custom-title","customTitle":"a \"q\" b/c","sessionId":"sid"}` {
		t.Errorf("lines %q", lines)
	}
	if err := AppendCustomTitle(f, "sid", " "); !errors.Is(err, ErrEmptyName) {
		t.Errorf("empty: %v", err)
	}
	if err := AppendCustomTitle(filepath.Join(t.TempDir(), "x"), "sid", "n"); !errors.Is(err, ErrTranscriptMissing) {
		t.Errorf("missing: %v", err)
	}
	// <, >, & must not be HTML-escaped
	AppendCustomTitle(f, "sid", "a<b>&c")
	if !strings.Contains(string(readFile(t, f)), `"a<b>&c"`) {
		t.Error("HTML escaped")
	}
}

func TestStars(t *testing.T) {
	f := filepath.Join(t.TempDir(), "s", "stars.json")
	s := NewStarStore(f)
	on, _ := s.Toggle("x")
	off, _ := s.Toggle("y")
	s.Toggle("y")
	if !on || !off {
		t.Fatalf("toggle results %v %v", on, off)
	}
	if !NewStarStore(f).Contains("x") {
		t.Error("x not persisted")
	}
	if err := s.Set("x", false); err != nil {
		t.Fatal(err)
	}
	if NewStarStore(f).Contains("x") {
		t.Error("x not removed")
	}
	if got := NewStarStore(f).IDs(); got == nil || len(got) != 0 {
		t.Errorf("ids %#v", got)
	}
}

func planRow(state SessionState, live bool, cwd string) SessionRow {
	r := SessionRow{SessionID: "sid", Name: "n", Cwd: cwd, State: state, IsLive: live}
	if live {
		r.Pid = 42
	}
	return r
}

func TestPlans(t *testing.T) {
	exists := func(p string) bool { return p == "/tmp" }
	p := PlanImport(planRow(StateWorking, true, "/tmp"), 0, exists)
	if p == nil || !p.Risky || p.Pid != 42 || p.Resume.ShellLine() != "claude --resume sid" || p.Resume.Cwd != "/tmp" || !p.CwdExists {
		t.Fatalf("%+v", p)
	}
	if !strings.Contains(p.ConfirmationTxt, "WARNING") {
		t.Error("risky plan needs warning")
	}
	if q := PlanImport(planRow(StateNeedsApproval, true, "/tmp"), 0, exists); !q.Risky {
		t.Error("needsApproval is risky")
	}
	if q := PlanImport(planRow(StateDone, true, "/tmp"), 0, exists); q.Risky || strings.Contains(q.ConfirmationTxt, "WARNING") {
		t.Errorf("%+v", q)
	}
	if PlanImport(planRow(StateEnded, false, "/tmp"), 0, exists) != nil {
		t.Error("past session cannot be imported")
	}
	if got := PlanPast(planRow(StateEnded, false, "/definitely/not/here"), exists); got.Kind != "cwdMissing" || got.Cwd != "/definitely/not/here" || got.SessionID != "sid" {
		t.Errorf("%+v", got)
	}
	if got := PlanPast(planRow(StateEnded, false, ""), exists); got.Kind != "cwdMissing" {
		t.Errorf("%+v", got)
	}
	if got := PlanPast(planRow(StateEnded, false, "/tmp"), exists); got.Kind != "ready" || got.Resume == nil {
		t.Errorf("%+v", got)
	}
	if !DirExists(t.TempDir()) || DirExists(filepath.Join(t.TempDir(), "x")) {
		t.Error("DirExists")
	}
	c := ResumeIn("sid", "/a b")
	if !reflect.DeepEqual(c.Arguments, []string{"--resume", "sid"}) {
		t.Errorf("%+v", c)
	}
	want := "cd '/a b' && claude --resume sid"
	if runtime.GOOS == "windows" {
		want = "Set-Location -LiteralPath '/a b'; claude --resume sid"
	}
	if got := c.LaunchLine(); got != want {
		t.Errorf("LaunchLine %q want %q", got, want)
	}
}

// spawn starts a child owned by this test and reports liveness via its own Wait (reaped, so no zombie).
func spawn(t *testing.T, name string, args ...string) (pid int, alive func(int) bool) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("unix helpers")
	}
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	var done atomic.Bool
	go func() { _ = cmd.Wait(); done.Store(true) }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	return cmd.Process.Pid, func(int) bool { return !done.Load() }
}

func TestTerminate(t *testing.T) {
	ctx := context.Background()
	pid, alive := spawn(t, "sleep", "60")
	if got, err := TerminateAndWait(ctx, pid, TerminateOptions{Timeout: 3 * time.Second, IsAlive: alive}); got != OutcomeExited || err != nil {
		t.Errorf("polite: %v %v", got, err)
	}
	pid, alive = spawn(t, "/bin/sh", "-c", "trap '' TERM; while :; do sleep 1; done")
	time.Sleep(300 * time.Millisecond) // let the trap install
	if got, err := TerminateAndWait(ctx, pid, TerminateOptions{Timeout: 500 * time.Millisecond, IsAlive: alive}); got != OutcomeKilled || err != nil {
		t.Errorf("stubborn: %v %v", got, err)
	}
	if got, _ := TerminateAndWait(ctx, 999_999, TerminateOptions{IsAlive: func(int) bool { return false }}); got != OutcomeAlreadyGone {
		t.Errorf("gone: %v", got)
	}
	// refusals never reach the OS: pid 0/1 and dead pids make no signal calls
	called := false
	opts := TerminateOptions{IsAlive: func(int) bool { return true }, Terminate: func(int, bool) error { called = true; return nil }}
	for _, p := range []int{-1, 0, 1} {
		if got, _ := TerminateAndWait(ctx, p, opts); got != OutcomeAlreadyGone || called {
			t.Errorf("pid %d: %v called=%v", p, got, called)
		}
	}
	// ESRCH from the OS counts as gone; other errors fail
	if got, _ := TerminateAndWait(ctx, 5, TerminateOptions{IsAlive: func(int) bool { return true }, Terminate: func(int, bool) error { return platform.ErrNoProcess }}); got != OutcomeAlreadyGone {
		t.Errorf("ESRCH: %v", got)
	}
	if got, err := TerminateAndWait(ctx, 5, TerminateOptions{IsAlive: func(int) bool { return true }, Terminate: func(int, bool) error { return os.ErrPermission }}); got != OutcomeFailed || err == nil {
		t.Errorf("EPERM: %v %v", got, err)
	}
	// a process that never dies reports failed after kill
	if got, err := TerminateAndWait(ctx, 5, TerminateOptions{Timeout: 20 * time.Millisecond, KillWait: 20 * time.Millisecond, PollInterval: 5 * time.Millisecond,
		IsAlive: func(int) bool { return true }, Terminate: func(int, bool) error { return nil }}); got != OutcomeFailed || err == nil {
		t.Errorf("immortal: %v %v", got, err)
	}
}

func TestPurgeRemovesEveryTraceOfOneSessionOnly(t *testing.T) {
	c := t.TempDir()
	const id, other = "11111111-2222-3333-4444-555555555555", "99999999-2222-3333-4444-555555555555"
	mk := func(p string, dir bool) {
		u := filepath.Join(c, p)
		if dir {
			os.MkdirAll(u, 0o755)
		} else {
			writeFile(t, u, "x")
		}
	}
	for _, s := range []string{id, other} {
		mk("projects/-a/"+s+".jsonl", false)
		mk("projects/-a/"+s+"/subagents", true)
		mk("projects/-b/"+s+".jsonl", false)
		mk("file-history/"+s+"/f@v1", false)
		mk("session-env/"+s, true)
		mk("debug/"+s+".txt", false)
		mk("todos/"+s+"-agent-"+s+".json", false)
	}
	writeFile(t, filepath.Join(c, "history.jsonl"), `{"display":"a","sessionId":"`+id+`"}`+"\n"+`{"display":"b","sessionId":"`+other+`"}`+"\n"+`not json `+id)
	removed, err := PurgeSession(id, c)
	if err != nil || len(removed) != 8 {
		t.Fatalf("removed %d err %v: %v", len(removed), err, removed)
	}
	var left []string
	filepath.WalkDir(c, func(p string, d os.DirEntry, _ error) error {
		rel, _ := filepath.Rel(c, p)
		left = append(left, rel)
		return nil
	})
	nOther := 0
	for _, p := range left {
		if strings.Contains(p, id) && !strings.HasPrefix(p, "history") {
			t.Errorf("leftover %s", p)
		}
		if strings.Contains(p, other) {
			nOther++
		}
	}
	if nOther != 9 {
		t.Errorf("other session entries %d, want 9", nOther)
	}
	want := `{"display":"b","sessionId":"` + other + `"}` + "\n" + `not json ` + id
	if got := string(readFile(t, filepath.Join(c, "history.jsonl"))); got != want {
		t.Errorf("history %q", got)
	}
	for _, bad := range []string{"1111", "", id[:8], strings.ToUpper(id) + "x", "../" + id} {
		if r, err := PurgeSession(bad, c); err != nil || r == nil || len(r) != 0 {
			t.Errorf("%q: %v %v", bad, r, err)
		}
	}
}

func skipWithoutGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
}

// jsq escapes backslashes so a Windows path can be pasted into a JSON string literal.
func jsq(s string) string { return strings.ReplaceAll(s, `\`, `\\`) }

func TestWorktree(t *testing.T) {
	skipWithoutGit(t)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	wt := filepath.Join(repo, ".claude", "worktrees", "probe")
	sh := func(dir string, args ...string) string {
		r, err := Git(append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		if err != nil || r.Status != 0 {
			t.Fatalf("git %v: %v %s", args, err, r.Err)
		}
		return strings.TrimSpace(string(r.Out))
	}
	sh(repo, "init", "-q")
	sh(repo, "commit", "-q", "--allow-empty", "-m", "init")
	base := sh(repo, "rev-parse", "HEAD")
	sh(repo, "worktree", "add", "-q", "-b", "worktree-probe", wt)
	sh(repo, "worktree", "lock", "--reason", "claude session", wt)
	tr := filepath.Join(repo, "t.jsonl")
	writeFile(t, tr, `{"type":"user","message":"hi"}`+"\n"+
		`{"type":"worktree-state","worktreeSession":{"originalCwd":"`+jsq(repo)+`","worktreePath":"`+jsq(wt)+`","worktreeName":"probe","worktreeBranch":"worktree-probe","originalHeadCommit":"`+base+`","sessionId":"S1"}}`)

	if ReadSessionWorktree(tr, "S2") != nil {
		t.Error("record belongs to another session")
	}
	w := ReadSessionWorktree(tr, "S1")
	if w == nil || w.Path != wt || w.Branch != "worktree-probe" || w.Repo != repo || w.BaseCommit != base {
		t.Fatalf("%+v", w)
	}
	if pw := w.PendingWork(); !pw.IsEmpty() || pw.Uncommitted == nil || pw.Commits == nil {
		t.Errorf("fresh worktree: %+v", pw)
	}
	writeFile(t, filepath.Join(wt, "new.txt"), "x")
	sh(wt, "commit", "-q", "--allow-empty", "-m", "wip")
	if pw := w.PendingWork(); !reflect.DeepEqual(pw.Uncommitted, []string{"?? new.txt"}) || len(pw.Commits) != 1 {
		t.Errorf("work %+v", pw)
	}

	row := func(id, cwd string) SessionRow {
		return SessionRow{SessionID: id, Name: id, Cwd: cwd, State: StateEnded}
	}
	dead, live := func(int) bool { return false }, func(int) bool { return true }
	keep := []struct {
		name string
		pid  int
		rows []SessionRow
		alv  func(int) bool
		want string // substring; "" = none
	}{
		{"own row and sibling outside", 0, []SessionRow{row("S1", wt), row("S3", repo)}, dead, ""},
		{"other session inside", 0, []SessionRow{row("S4", wt+"/sub")}, dead, "S4"},
		{"lock without pid", 0, nil, live, ""},
	}
	for _, c := range keep {
		got := w.KeepReason("S1", c.pid, c.rows, c.alv)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	sh(repo, "worktree", "unlock", wt)
	sh(repo, "worktree", "lock", "--reason", "claude session probe (pid 4242 start x)", wt)
	lock := []struct {
		name string
		pid  int
		alv  func(int) bool
		want string
	}{
		{"our own Claude", 4242, live, ""},
		{"another running Claude", 7, live, "4242"},
		{"stale lock", 7, dead, ""},
	}
	for _, c := range lock {
		got := w.KeepReason("S1", c.pid, nil, c.alv)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", c.name, got)
		}
	}

	if err := w.Remove(); err != nil {
		t.Fatal(err)
	}
	if w.Exists() {
		t.Error("worktree dir still exists")
	}
	if b := sh(repo, "branch"); strings.Contains(b, "worktree-probe") {
		t.Errorf("branch survived: %s", b)
	}
	if err := w.Remove(); err != nil { // already gone: still fine
		t.Errorf("second remove: %v", err)
	}
}

func TestExitedWorktreeIsNil(t *testing.T) {
	tr := filepath.Join(t.TempDir(), "t.jsonl")
	writeFile(t, tr, `{"type":"worktree-state","worktreeSession":{"originalCwd":"/r","worktreePath":"/r/w","worktreeBranch":"b","sessionId":"S1"}}`+"\n"+`{"type":"worktree-state","worktreeSession":null}`)
	if ReadSessionWorktree(tr, "S1") != nil {
		t.Error("exited worktree must be nil")
	}
	if ReadSessionWorktree(filepath.Join(t.TempDir(), "none"), "S1") != nil {
		t.Error("missing transcript must be nil")
	}
}

func TestRunHelper(t *testing.T) {
	skipWithoutGit(t)
	r, err := Git("--version")
	if err != nil || r.Status != 0 || !strings.HasPrefix(string(r.Out), "git version") {
		t.Errorf("%+v %v", r, err)
	}
	r, err = Git("definitely-not-a-subcommand")
	if err != nil || r.Status == 0 || r.Err == "" {
		t.Errorf("non-zero exit must not be an error: %+v %v", r, err)
	}
	if _, err := Run("burrow-no-such-binary-xyz"); err == nil {
		t.Error("missing binary must error")
	}
}

func TestPathsEnvOverrides(t *testing.T) {
	c, s, f := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "x.json")
	t.Setenv("BURROW_CLAUDE_DIR", c)
	t.Setenv("BURROW_STATE_DIR", s)
	t.Setenv("BURROW_SETTINGS_FILE", f)
	p := DefaultPaths()
	if p.ClaudeDir != c || p.AppSupportDir != s || p.SettingsFile() != f {
		t.Errorf("%+v", p)
	}
	for got, want := range map[string]string{
		p.SessionsDir(): filepath.Join(c, "sessions"), p.ProjectsDir(): filepath.Join(c, "projects"),
		p.StarsFile(): filepath.Join(s, "stars.json"), p.EventsFile(): filepath.Join(s, "events.jsonl"),
	} {
		if got != want {
			t.Errorf("%s != %s", got, want)
		}
	}
	t.Setenv("BURROW_SETTINGS_FILE", "")
	if got := DefaultPaths().SettingsFile(); got != filepath.Join(c, "settings.json") {
		t.Errorf("settings default %s", got)
	}
	t.Setenv("BURROW_CLAUDE_DIR", "")
	t.Setenv("BURROW_STATE_DIR", "")
	if d := DefaultPaths(); d.ClaudeDir != platform.ClaudeDir() || d.AppSupportDir != platform.AppDataDir() {
		t.Errorf("defaults %+v", d)
	}
}
