package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// End to end over temp dirs only: live file + transcript + hooks + stars + rename + purge.
func TestEngineEndToEnd(t *testing.T) {
	root := t.TempDir()
	p := Paths{ClaudeDir: filepath.Join(root, "claude"), AppSupportDir: filepath.Join(root, "state")}
	const sid = "22222222-2222-4222-8222-222222222222"
	tr := filepath.Join(p.ProjectsDir(), "-tmp-proj", sid+".jsonl")
	writeFile(t, tr, string(readFile(t, fixture(t, "transcript.jsonl"))))
	// a live file for the same session, status waiting; pid is this test process so it is "alive"
	now := time.Now()
	lj, _ := json.Marshal(map[string]any{"pid": os.Getpid(), "sessionId": sid, "cwd": "/tmp/proj", "startedAt": now.Add(-time.Hour).UnixMilli(),
		"status": "waiting", "waitingFor": "approve Bash", "statusUpdatedAt": now.UnixMilli(), "updatedAt": now.UnixMilli()})
	writeFile(t, filepath.Join(p.SessionsDir(), "1.json"), string(lj))

	e := NewEngine(p)
	if st := e.Refresh(); st.Reparsed != 1 {
		t.Fatalf("%+v", st)
	}
	r, ok := e.Row(sid)
	if !ok || !r.IsLive || r.State != StateNeedsApproval || r.WaitingFor != "approve Bash" || r.Name != "final-name" {
		t.Fatalf("%+v", r)
	}
	// a hook event older than the status does not win; a newer one does
	RecordHook([]byte(`{"session_id":"`+sid+`","hook_event_name":"Stop","permission_mode":"plan"}`), p.EventsFile(), now.Add(-time.Minute), 0)
	e.Refresh()
	if r, _ = e.Row(sid); r.State != StateNeedsApproval || r.PermissionMode != "plan" {
		t.Errorf("old hook: %+v", r)
	}
	RecordHook([]byte(`{"session_id":"`+sid+`","hook_event_name":"UserPromptSubmit"}`), p.EventsFile(), now.Add(time.Minute), 0)
	e.Refresh()
	if r, _ = e.Row(sid); r.State != StateWorking {
		t.Errorf("new hook: %+v", r)
	}
	e.SetScreenMode(sid, "auto")
	if r, _ = e.Row(sid); r.PermissionMode != "auto" {
		t.Errorf("screen mode: %+v", r)
	}

	if on, err := e.ToggleStar(sid); err != nil || !on {
		t.Fatal(on, err)
	}
	if secs := e.Sections(SessionQuery{}); secs[0].Kind != SectionStarred {
		t.Errorf("%+v", secs)
	}
	if cmd, err := e.Rename(sid, "new name"); err != nil || cmd != "/rename new name" {
		t.Errorf("live rename: %q %v", cmd, err)
	}
	if w := e.Worktree(sid); w != nil {
		t.Errorf("unexpected worktree %+v", w)
	}

	// session goes away: past rename appends to the transcript and shows after refresh
	os.Remove(filepath.Join(p.SessionsDir(), "1.json"))
	e.Refresh()
	if cmd, err := e.Rename(sid, "past name"); err != nil || cmd != "" {
		t.Fatalf("past rename: %q %v", cmd, err)
	}
	e.Refresh()
	if r, _ = e.Row(sid); r.IsLive || r.State != StateEnded || r.Name != "past name" {
		t.Errorf("%+v", r)
	}
	if _, err := e.Rename("nope", "x"); err == nil {
		t.Error("rename of unknown session must fail")
	}
	if rm, err := e.Purge(sid); err != nil || len(rm) == 0 {
		t.Fatalf("purge: %v %v", rm, err)
	}
	if _, ok := e.Row(sid); ok {
		t.Error("row survives purge")
	}
	if _, err := os.Stat(tr); err == nil {
		t.Error("transcript survives purge")
	}
}

func TestEngineHookInstallerHonoursSettingsOverride(t *testing.T) {
	f := filepath.Join(t.TempDir(), "settings.json")
	e := NewEngine(Paths{ClaudeDir: t.TempDir(), AppSupportDir: t.TempDir(), SettingsOverride: f})
	if _, err := e.HookInstaller("/x/burrow-hook").Install(); err != nil {
		t.Fatal(err)
	}
	if !e.HookInstaller("/x/burrow-hook").IsInstalled() {
		t.Error("not installed at override path")
	}
}
