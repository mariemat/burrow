package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

const notifStdin = `{"session_id":"s1","hook_event_name":"Notification","cwd":"/x","notification_type":"permission_prompt","message":"Claude needs your permission to use Bash","transcript_path":"/t"}`

func TestEventAndTracker(t *testing.T) {
	f := filepath.Join(t.TempDir(), "events.jsonl")
	RecordHook([]byte(notifStdin), f, time.Unix(100, 0), 0)
	RecordHook([]byte(`{"session_id":"s1","hook_event_name":"PreToolUse","tool_name":"Bash"}`), f, time.Unix(101, 0), 0)
	RecordHook([]byte("not json"), f, time.Now(), 0) // ignored, no crash
	tr := NewHookStateTracker()
	tr.Poll(f)
	if tr.States["s1"].State != StateWorking {
		t.Errorf("state %v", tr.States["s1"])
	}
	RecordHook([]byte(`{"session_id":"s1","hook_event_name":"Stop","permission_mode":"acceptEdits"}`), f, time.Unix(102, 0), 0)
	tr.Poll(f)
	if tr.States["s1"].State != StateDone || tr.Modes["s1"].Mode != "acceptEdits" {
		t.Errorf("state=%v mode=%v", tr.States["s1"], tr.Modes["s1"])
	}
	ev, ok := MakeHookEvent([]byte(notifStdin), time.Now(), 0)
	if !ok {
		t.Fatal("makeEvent")
	}
	if s, ok := HookState(ev); !ok || s != StateNeedsApproval {
		t.Errorf("notification -> %v", s)
	}
}

func TestHookStateMapping(t *testing.T) {
	cases := []struct {
		ev    HookEvent
		want  SessionState
		known bool
	}{
		{HookEvent{Event: "UserPromptSubmit"}, StateWorking, true},
		{HookEvent{Event: "PostToolUse"}, StateWorking, true},
		{HookEvent{Event: "Stop"}, StateDone, true},
		{HookEvent{Event: "SubagentStop"}, StateDone, true},
		{HookEvent{Event: "SessionStart"}, StateDone, true},
		{HookEvent{Event: "SessionEnd"}, StateEnded, true},
		{HookEvent{Event: "Notification", NotificationType: "idle_prompt"}, StateDone, true},
		{HookEvent{Event: "Notification", NotificationType: "elicitation_dialog"}, StateNeedsApproval, true},
		{HookEvent{Event: "Notification", Message: "Claude needs your attention"}, StateNeedsApproval, true},
		{HookEvent{Event: "Notification", Message: "hello"}, "", false},
		{HookEvent{Event: "Notification", NotificationType: "other", Message: "permission"}, "", false},
		{HookEvent{Event: "Whatever"}, "", false},
	}
	for _, c := range cases {
		got, ok := HookState(c.ev)
		if got != c.want || ok != c.known {
			t.Errorf("%+v -> %v,%v", c.ev, got, ok)
		}
	}
}

func TestTrackerOrderingTruncationAndPartialLines(t *testing.T) {
	f := filepath.Join(t.TempDir(), "e.jsonl")
	line := func(ts int, ev string) string {
		b, _ := json.Marshal(HookEvent{Ts: float64(ts), SessionID: "s", Event: ev})
		return string(b)
	}
	tr := NewHookStateTracker()
	// newer event first, then an older one: older must not clobber
	writeFile(t, f, line(2000, "Stop")+"\n"+line(1000, "PreToolUse")+"\n")
	tr.Poll(f)
	if tr.States["s"].State != StateDone {
		t.Errorf("older event won: %v", tr.States["s"])
	}
	// partial trailing line is carried until completed
	full := line(3000, "PreToolUse")
	fh, _ := os.OpenFile(f, os.O_APPEND|os.O_WRONLY, 0)
	fh.WriteString(full[:10])
	fh.Close()
	tr.Poll(f)
	if tr.States["s"].State != StateDone {
		t.Error("partial line applied")
	}
	fh, _ = os.OpenFile(f, os.O_APPEND|os.O_WRONLY, 0)
	fh.WriteString(full[10:] + "\n")
	fh.Close()
	tr.Poll(f)
	if tr.States["s"].State != StateWorking {
		t.Errorf("completed line not applied: %v", tr.States["s"])
	}
	// truncation/rotation restarts from the top
	writeFile(t, f, line(4000, "SessionEnd")+"\n")
	tr.Poll(f)
	if tr.States["s"].State != StateEnded {
		t.Errorf("after truncate: %v", tr.States["s"])
	}
	tr.Poll(filepath.Join(t.TempDir(), "missing")) // no crash
}

func TestHookEventLimitsAndRotation(t *testing.T) {
	long := strings.Repeat("é", 300)
	ev, ok := MakeHookEvent([]byte(`{"session_id":"s","hook_event_name":"Notification","message":"`+long+`"}`), time.Unix(5, 0), 9)
	if !ok || len([]rune(ev.Message)) != 240 || ev.Ppid != 9 || ev.Ts != 5000 {
		t.Errorf("%+v", ev)
	}
	for _, bad := range []string{`{}`, `{"session_id":"s"}`, `{"hook_event_name":"x"}`, `[]`, `x`} {
		if _, ok := MakeHookEvent([]byte(bad), time.Now(), 0); ok {
			t.Errorf("%s accepted", bad)
		}
	}
	f := filepath.Join(t.TempDir(), "sub", "events.jsonl")
	writeFile(t, f, strings.Repeat("x", maxEventsFileBytes+1))
	if err := AppendHookEvent(ev, f); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f + ".old"); err != nil {
		t.Errorf("no rotation: %v", err)
	}
	if b := readFile(t, f); bytes.Count(b, []byte("\n")) != 1 {
		t.Errorf("new file should hold one line")
	}
}

func TestInstallUninstall(t *testing.T) {
	f := filepath.Join(t.TempDir(), "settings.json")
	orig := `{"model":"opus","hooks":{"Stop":[{"hooks":[{"type":"command","command":"/usr/bin/say done"}]}],"PostToolUse":[{"matcher":"Edit","hooks":[{"type":"command","command":"fmt"}]}]},"permissions":{"allow":["Bash(ls)"]}}`
	writeFile(t, f, orig)
	inst := NewHookInstaller(f, "/Applications/burrow.app/Contents/MacOS/burrow-hook")
	r1, err := inst.Install()
	if err != nil || !r1.Changed || r1.Backup == "" || !inst.IsInstalled() {
		t.Fatalf("install: %+v %v", r1, err)
	}
	if string(readFile(t, r1.Backup)) != orig {
		t.Error("backup differs from original")
	}
	after1 := readFile(t, f)
	r2, err := inst.Install() // idempotent
	if err != nil || r2.Changed {
		t.Fatalf("second install: %+v %v", r2, err)
	}
	if !bytes.Equal(readFile(t, f), after1) {
		t.Error("file changed on idempotent install")
	}
	var o map[string]any
	if err := json.Unmarshal(after1, &o); err != nil {
		t.Fatal(err)
	}
	hooks := o["hooks"].(map[string]any)
	keys := []string{}
	for k := range hooks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := append(append([]string{}, HookEvents...), "PostToolUse")
	sort.Strings(want)
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("keys %v want %v", keys, want)
	}
	if len(hooks["Stop"].([]any)) != 2 || o["model"] != "opus" {
		t.Errorf("Stop groups / model not preserved: %v", o)
	}
	r3, err := inst.Uninstall()
	if err != nil || !r3.Changed || inst.IsInstalled() {
		t.Fatalf("uninstall: %+v %v", r3, err)
	}
	var back, orig2 any
	json.Unmarshal(readFile(t, f), &back)
	json.Unmarshal([]byte(orig), &orig2)
	if !reflect.DeepEqual(back, orig2) {
		t.Errorf("uninstall did not restore: %s", readFile(t, f))
	}
	if r, err := inst.Uninstall(); err != nil || r.Changed {
		t.Errorf("second uninstall: %+v %v", r, err)
	}
}

func TestInstallerEdgeCases(t *testing.T) {
	d := t.TempDir()
	bin := "/opt/my tools/burrow-hook"
	missing := NewHookInstaller(filepath.Join(d, "new", "settings.json"), bin)
	if r, err := missing.Install(); err != nil || r.Backup != "" || !missing.IsInstalled() {
		t.Errorf("fresh install: %+v %v", r, err)
	}
	if !strings.Contains(string(readFile(t, missing.SettingsFile)), `\"/opt/my tools/burrow-hook\"`) {
		t.Errorf("path with space must be quoted: %s", readFile(t, missing.SettingsFile))
	}
	bad := filepath.Join(d, "bad.json")
	writeFile(t, bad, "{oops")
	if _, err := NewHookInstaller(bad, bin).Install(); !errors.Is(err, ErrInvalidJSON) {
		t.Errorf("want ErrInvalidJSON, got %v", err)
	}
	if string(readFile(t, bad)) != "{oops" {
		t.Error("invalid file modified")
	}
	arr := filepath.Join(d, "arr.json")
	writeFile(t, arr, "[1]")
	if _, err := NewHookInstaller(arr, bin).Install(); !errors.Is(err, ErrNotAnObject) {
		t.Errorf("want ErrNotAnObject, got %v", err)
	}
	blank := filepath.Join(d, "blank.json")
	writeFile(t, blank, " \n\t")
	if r, err := NewHookInstaller(blank, bin).Install(); err != nil || !r.Changed {
		t.Errorf("blank file: %+v %v", r, err)
	}
	// uninstall of a missing file is a no-op and creates nothing
	nofile := filepath.Join(d, "none.json")
	if r, err := NewHookInstaller(nofile, bin).Uninstall(); err != nil || r.Changed {
		t.Errorf("%+v %v", r, err)
	}
	if _, err := os.Stat(nofile); err == nil {
		t.Error("uninstall created a file")
	}
}

func TestInstallerReplacesLegacyAndOtherPaths(t *testing.T) {
	f := filepath.Join(t.TempDir(), "s.json")
	writeFile(t, f, `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"\"/old path/claudr-hook\"","timeout":1}]}],"SessionEnd":[{"hooks":[{"type":"command","command":"C:\\x\\burrow-hook.exe"}]}]}}`)
	inst := NewHookInstaller(f, "/new/burrow-hook")
	if _, err := inst.Install(); err != nil {
		t.Fatal(err)
	}
	s := string(readFile(t, f))
	if strings.Contains(s, "claudr-hook") || strings.Contains(s, `C:\\x`) || strings.Count(s, "/new/burrow-hook") != len(HookEvents) {
		t.Errorf("not replaced in place: %s", s)
	}
}

func TestFooterMode(t *testing.T) {
	cases := []struct{ footer, mode string }{
		{"⏵⏵ auto mode on (shift+tab to cycle)", "auto"}, {"⏵⏵ accept edits on", "acceptEdits"},
		{"⏸ plan mode on (shift+tab to cycle)", "plan"}, {"⏸ manual mode on", "default"},
		{"⏵⏵ bypass permissions on", "bypassPermissions"}, {"  ▸▸ auto mode on (s", "auto"},
	}
	for _, c := range cases {
		if got := ParseFooterMode("● some output\n\n> \n  "+c.footer+"\n", 0); got != c.mode {
			t.Errorf("%q -> %q want %q", c.footer, got, c.mode)
		}
	}
	for name, screen := range map[string]string{
		"prose":  "● You can turn plan mode on with shift+tab\n> \n",
		"empty":  "",
		"buried": "⏸ plan mode on\n" + strings.Repeat("line\n", 9),
	} {
		if got := ParseFooterMode(screen, 0); got != "" {
			t.Errorf("%s: got %q", name, got)
		}
	}
	if got := ParseFooterMode("⏸ plan mode on\nmore\n⏵⏵ auto mode on\n", 0); got != "auto" {
		t.Errorf("bottom-most must win, got %q", got)
	}
}

func TestHookCommand(t *testing.T) {
	for _, c := range []struct{ path, goos, want string }{
		{"/opt/burrow/burrow-hook", "linux", "/opt/burrow/burrow-hook"},
		{"/Applications/My Apps/burrow.app/Contents/MacOS/burrow-hook", "darwin", `"/Applications/My Apps/burrow.app/Contents/MacOS/burrow-hook"`},
		{`C:\Tools\burrow-hook.exe`, "windows", "C:/Tools/burrow-hook.exe"},
		{`C:\Program Files\Burrow\burrow-hook.exe`, "windows", `"C:/Program Files/Burrow/burrow-hook.exe"`},
	} {
		got := hookCommand(c.path, c.goos)
		if got != c.want {
			t.Errorf("hookCommand(%q, %s) = %q, want %q", c.path, c.goos, got, c.want)
		}
		if !isOurHook(got) {
			t.Errorf("isOurHook(%q) = false", got)
		}
	}
}
