package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScansFixture(t *testing.T) {
	e := ScanTranscript(fixture(t, "transcript.jsonl"))
	if e == nil {
		t.Fatal("nil")
	}
	checks := []struct {
		name      string
		got, want any
	}{
		{"cwd", e.Cwd, "/tmp/proj"},
		{"firstPrompt", e.FirstPrompt, "Fix the flaky test in foo"},
		{"customTitle", e.CustomTitle, "final-name"},
		{"aiTitle", e.AITitle, "Latest AI title"},
		{"title", e.Title, "final-name"},
		{"titleSource", e.TitleSource, TitleCustom},
		{"permissionMode", e.PermissionMode, "plan"},
		{"sessionId", e.SessionID, "transcript"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if !e.FirstTimestamp.Equal(mustTime(t, "2026-11-12T09:20:20.615Z")) {
		t.Errorf("first = %v", e.FirstTimestamp)
	}
	if !e.LastTimestamp.Equal(mustTime(t, "2026-11-12T11:30:45.250Z")) {
		t.Errorf("last = %v", e.LastTimestamp)
	}
}

func TestTitleFallbacks(t *testing.T) {
	f := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, f, `{"type":"user","message":{"role":"user","content":"hi there"},"timestamp":"2026-01-01T00:00:00Z","cwd":"/x"}`)
	if e := ScanTranscript(f); e.TitleSource != TitlePrompt || e.Title != "hi there" {
		t.Errorf("prompt: %+v", e)
	}
	writeFile(t, f, "")
	if e := ScanTranscript(f); e.TitleSource != TitleNone {
		t.Errorf("empty: %+v", e)
	}
	if ScanTranscript(filepath.Join(t.TempDir(), "nope.jsonl")) != nil {
		t.Error("missing file should give nil")
	}
	long := make([]byte, 0, 300)
	for i := 0; i < 300; i++ {
		long = append(long, 'x')
	}
	writeFile(t, f, `{"type":"user","message":{"content":"`+string(long)+`"}}`)
	if e := ScanTranscript(f); len([]rune(e.FirstPrompt)) != 141 {
		t.Errorf("long prompt should be 140 runes + ellipsis, got %d", len([]rune(e.FirstPrompt)))
	}
}

func TestPromptFiltering(t *testing.T) {
	cases := []struct{ name, content, want string }{
		{"system reminder", "<system-reminder>x</system-reminder>", ""},
		{"interrupt", "[Request interrupted by user]", ""},
		{"caveat", "Caveat: blah", ""},
		{"whitespace", "  a\n b\t c ", "a b c"},
	}
	for _, c := range cases {
		o := map[string]any{"type": "user", "message": map[string]any{"content": c.content}}
		if got := promptText(o); got != c.want {
			t.Errorf("%s: %q want %q", c.name, got, c.want)
		}
	}
}

func TestDateParser(t *testing.T) {
	cases := []struct {
		in   string
		want time.Time
		ok   bool
	}{
		{"1970-01-02T00:00:00Z", time.Unix(86400, 0), true},
		{"2026-11-12T09:20:20.500+01:00", mustTimeNoT("2026-11-12T08:20:20.5Z"), true},
		{"2026-11-12T09:20:20.500+0100", mustTimeNoT("2026-11-12T08:20:20.5Z"), true},
		{"2026-11-12 09:20:20Z", mustTimeNoT("2026-11-12T09:20:20Z"), true},
		{"nonsense", time.Time{}, false},
		{"", time.Time{}, false},
	}
	for _, c := range cases {
		got, ok := ParseTime(c.in)
		if ok != c.ok || (ok && !got.Equal(c.want)) {
			t.Errorf("ParseTime(%q) = %v,%v want %v,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func mustTimeNoT(s string) time.Time { t, _ := time.Parse(time.RFC3339Nano, s); return t }

func TestIncrementalIndexAndCache(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "projects", "-tmp-proj")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	const sid = "22222222-2222-4222-8222-222222222222"
	t1 := filepath.Join(proj, sid+".jsonl")
	if err := os.WriteFile(t1, readFile(t, fixture(t, "transcript.jsonl")), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(root, "cache", "idx.json")
	idx := NewHistoryIndex(filepath.Join(root, "projects"), cache)
	if got := idx.Refresh(); got != (RefreshStats{Total: 1, Reparsed: 1}) {
		t.Errorf("first refresh %+v", got)
	}
	if got := idx.Refresh(); got.Reused != 1 || got.Reparsed != 0 {
		t.Errorf("second refresh %+v", got)
	}
	// new process: loads from disk cache
	idx2 := NewHistoryIndex(filepath.Join(root, "projects"), cache)
	if got := idx2.Refresh(); got.Reparsed != 0 || got.Reused != 1 {
		t.Errorf("cache load %+v", got)
	}
	if n := len(idx2.Entries()); n != 1 {
		t.Errorf("entries %d", n)
	}
	// rename appends -> size/mtime change -> reparsed
	if err := AppendCustomTitle(t1, sid, "renamed"); err != nil {
		t.Fatal(err)
	}
	if got := idx2.Refresh(); got.Reparsed != 1 {
		t.Errorf("after rename %+v", got)
	}
	if e, ok := idx2.Entry(sid); !ok || e.Title != "renamed" {
		t.Errorf("entry %+v ok=%v", e, ok)
	}
	if err := os.Remove(t1); err != nil {
		t.Fatal(err)
	}
	if got := idx2.Refresh(); got.Removed != 1 {
		t.Errorf("after delete %+v", got)
	}
	// corrupt cache is ignored
	if err := os.WriteFile(cache, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := NewHistoryIndex(filepath.Join(root, "projects"), cache).Refresh(); got.Total != 0 {
		t.Errorf("corrupt cache %+v", got)
	}
}
