package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"burrow/desktop/internal/core"
)

func TestRunAppendsEvent(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BURROW_STATE_DIR", dir)
	p := core.DefaultPaths()
	if p.AppSupportDir != dir {
		t.Fatalf("env override ignored: %q", p.AppSupportDir)
	}
	run(strings.NewReader(`{"session_id":"s1","hook_event_name":"Stop","permission_mode":"plan"}`), p, 77)
	run(strings.NewReader("not json"), p, 77)
	b, err := os.ReadFile(filepath.Join(dir, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], `"sessionId":"s1"`) || !strings.Contains(lines[0], `"ppid":77`) {
		t.Fatalf("unexpected events: %q", b)
	}
}
