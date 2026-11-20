package core

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// nil slices reach JS as null; every API result must marshal without "null" for slices.
func TestNoNilSlicesInJSON(t *testing.T) {
	empty := t.TempDir()
	p := Paths{ClaudeDir: filepath.Join(empty, "claude"), AppSupportDir: filepath.Join(empty, "state")}
	e := NewEngine(p)
	e.Refresh()
	var zero SessionStore
	full := mkStore(time.Now())
	q := SessionQuery{}
	for _, gq := range []SessionQuery{q, {GroupByCwd: true}, {Search: "zzz"}, {Scope: ScopeHistory, Filter: FilterStarred}} {
		if gq.Search == "zzz" || gq.Scope == ScopeHistory {
			// filtered-away result sets must still be [], not null
			check(t, "full "+gq.Search, full.Sections(gq))
			check(t, "full flat", full.FlatRows(gq))
		}
	}
	purged, _ := PurgeSession("not-a-uuid", empty)
	cases := map[string]any{
		"engine sections":      e.Sections(q),
		"engine sections grp":  e.Sections(SessionQuery{GroupByCwd: true}),
		"engine flat":          e.FlatRows(q),
		"engine all":           e.AllRows(),
		"engine shortcuts":     e.StarredShortcuts(9),
		"zero store sections":  zero.Sections(q),
		"zero store flat":      zero.FlatRows(q),
		"zero store all":       zero.AllRows(),
		"zero store shortcuts": zero.StarredShortcuts(9),
		"live read missing":    ReadLiveSessions(filepath.Join(empty, "nope"), nil),
		"index entries":        NewHistoryIndex(empty, "").Entries(),
		"stars ids":            NewStarStore(filepath.Join(empty, "s.json")).IDs(),
		"purge":                purged,
		"pending work":         SessionWorktree{Path: filepath.Join(empty, "nowt"), Repo: empty}.PendingWork(),
		"sessions grp":         full.Sections(SessionQuery{GroupByCwd: true}),
		"import plan":          PlanImport(SessionRow{SessionID: "x", IsLive: true, Pid: 3, Cwd: empty}, 0, nil),
		"past plan":            PlanPast(SessionRow{SessionID: "x"}, nil),
		"resume":               ResumeIn("x", empty),
		"tracker":              NewHookStateTracker(),
		"store snapshot":       e.snapshot(),
		"installer":            NewHookInstaller("x", "y"),
		"engine search":        e.Sections(SessionQuery{Search: "q"}),
	}
	for name, v := range cases {
		check(t, name, v)
	}
}

func check(t *testing.T, name string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Errorf("%s: %v", name, err)
		return
	}
	if strings.Contains(string(b), "null") {
		t.Errorf("%s: contains null: %s", name, b)
	}
}

func TestSectionsAreEmptyArrays(t *testing.T) {
	b, _ := json.Marshal(SessionStore{}.Sections(SessionQuery{}))
	if string(b) != "[]" {
		t.Errorf("got %s", b)
	}
	b, _ = json.Marshal(mkStore(time.Now()).FlatRows(SessionQuery{Search: "zzz"}))
	if string(b) != "[]" {
		t.Errorf("got %s", b)
	}
}
