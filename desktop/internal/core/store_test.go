package core

import (
	"reflect"
	"sort"
	"testing"
	"time"
)

func mkStore(now time.Time) SessionStore {
	h := func(id, cwd, title string, ago time.Duration) HistoryEntry {
		return HistoryEntry{SessionID: id, Path: "/p/" + id + ".jsonl", Cwd: cwd, FirstTimestamp: now.Add(-ago - 100*time.Second),
			LastTimestamp: now.Add(-ago), Title: title, TitleSource: TitleAI, AITitle: title}
	}
	s := SessionStore{}
	s.History = []HistoryEntry{h("a", "/w/alpha", "Alpha work", 5000*time.Second), h("b", "/w/beta", "Beta thing", 9000*time.Second), h("c", "/w/alpha", "Charlie", 100*time.Second)}
	s.Live = []LiveSession{
		{Pid: 7, SessionID: "b", Cwd: "/w/beta", StartedAt: now.Add(-3000 * time.Second), Name: "beta-live", NameSource: "user",
			Status: "idle", UpdatedAt: now.Add(-60 * time.Second), StatusUpdatedAt: now.Add(-60 * time.Second)},
		{Pid: 8, SessionID: "d", Cwd: "/w/delta", StartedAt: now.Add(-10 * time.Second), Name: "delta", NameSource: "derived",
			Status: "busy", UpdatedAt: now, StatusUpdatedAt: now},
	}
	return s
}

func TestCreatedIgnoresResume(t *testing.T) {
	s := mkStore(time.Now())
	rows := rowsByID(s.AllRows())
	var bFirst time.Time
	for _, h := range s.History {
		if h.SessionID == "b" {
			bFirst = h.FirstTimestamp
		}
	}
	// "b" was resumed 3000s ago but its transcript starts 9100s ago
	if !rows["b"].Created.Equal(bFirst) || !rows["b"].Started.After(rows["b"].Created) {
		t.Errorf("created/started: %+v", rows["b"])
	}
	order := ids(s.FlatRows(SessionQuery{Sort: SortCreatedOldest}))
	if idx(order, "b") >= idx(order, "a") {
		t.Errorf("order %v", order)
	}
	for in, want := range map[string]SessionSort{"startedNewest": SortCreatedNewest, "startedOldest": SortCreatedOldest, "name": SortName} {
		if got, ok := ParseSavedSort(in); !ok || got != want {
			t.Errorf("ParseSavedSort(%q) = %v,%v", in, got, ok)
		}
	}
	if _, ok := ParseSavedSort("bogus"); ok {
		t.Error("bogus accepted")
	}
}

func idx(a []string, x string) int {
	for i, v := range a {
		if v == x {
			return i
		}
	}
	return -1
}

func TestMergeAndState(t *testing.T) {
	s := mkStore(time.Now())
	rows := rowsByID(s.AllRows())
	if len(rows) != 4 {
		t.Fatalf("rows %d", len(rows))
	}
	if r := rows["b"]; r.Name != "beta-live" || !r.IsLive || r.State != StateDone {
		t.Errorf("b: %+v", r)
	}
	if rows["d"].State != StateWorking || rows["a"].State != StateEnded {
		t.Errorf("d=%v a=%v", rows["d"].State, rows["a"].State)
	}
	s.HookStates = map[string]HookInfo{"d": {StateNeedsApproval, time.Now().Add(time.Second), "Notification"}}
	if got := rowsByID(s.AllRows())["d"].State; got != StateNeedsApproval {
		t.Errorf("hook override: %v", got)
	}
	if rows["a"].PermissionMode != "" {
		t.Error("not live: no mode")
	}
	s.HookModes = map[string]ModeInfo{"d": {"auto", time.Now()}}
	if got := rowsByID(s.AllRows())["d"].PermissionMode; got != "auto" {
		t.Errorf("mode %q", got)
	}
	s.ScreenModes = map[string]string{"d": "plan"}
	if got := rowsByID(s.AllRows())["d"].PermissionMode; got != "plan" {
		t.Errorf("screen mode must win, got %q", got)
	}
}

func TestDisplayName(t *testing.T) {
	cases := []struct {
		name string
		l    *LiveSession
		h    *HistoryEntry
		cwd  string
		want string
	}{
		{"user-set live name wins", &LiveSession{Name: "mine", NameSource: "user"}, &HistoryEntry{CustomTitle: "c"}, "/x/y", "mine"},
		{"custom beats derived", &LiveSession{Name: "empty-2e", NameSource: "derived"}, &HistoryEntry{CustomTitle: "c", AITitle: "a"}, "", "c"},
		{"ai beats derived", &LiveSession{Name: "empty-2e", NameSource: "derived"}, &HistoryEntry{AITitle: "a"}, "", "a"},
		{"derived beats title", &LiveSession{Name: "d", NameSource: "auto"}, &HistoryEntry{Title: "t"}, "", "d"},
		{"title", nil, &HistoryEntry{Title: "t"}, "/x/y", "t"},
		{"cwd base", nil, &HistoryEntry{}, "/x/proj", "proj"},
		{"id prefix", nil, &HistoryEntry{SessionID: "abcdefghijk"}, "", "abcdefgh"},
	}
	for _, c := range cases {
		var l LiveSession
		var h HistoryEntry
		if c.l != nil {
			l = *c.l
		}
		if c.h != nil {
			h = *c.h
		}
		if got := displayName(l, c.l != nil, h, c.h != nil, c.cwd); got != c.want {
			t.Errorf("%s: %q want %q", c.name, got, c.want)
		}
	}
}

func TestScopesFiltersSortsGroupsStars(t *testing.T) {
	s := mkStore(time.Now())
	s.Stars = map[string]bool{"a": true}
	s.HookStates = map[string]HookInfo{"d": {StateNeedsApproval, time.Now().Add(time.Second), "Notification"}}
	sorted := func(r []SessionRow) []string { x := ids(r); sort.Strings(x); return x }
	flat := func(q SessionQuery) []SessionRow { return s.FlatRows(q) }
	tab := []struct {
		name string
		q    SessionQuery
		want []string
	}{
		{"live keeps starred", SessionQuery{Scope: ScopeLive}, []string{"a", "b", "d"}},
		{"live keepInLive", SessionQuery{Scope: ScopeLive, KeepInLive: []string{"c"}}, []string{"a", "b", "c", "d"}},
		{"history", SessionQuery{Scope: ScopeHistory}, []string{"a", "c"}},
		{"needsApproval", SessionQuery{Filter: FilterNeedsApproval}, []string{"d"}},
		{"starred", SessionQuery{Filter: FilterStarred}, []string{"a"}},
		{"done", SessionQuery{Filter: FilterDone}, []string{"b"}},
		{"working", SessionQuery{Filter: FilterWorking}, []string{}},
	}
	for _, c := range tab {
		if got := sorted(flat(c.q)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v want %v", c.name, got, c.want)
		}
	}
	byName := s.Sections(SessionQuery{Sort: SortName})
	if byName[0].Kind != SectionStarred {
		t.Error("starred on top")
	}
	var names []string
	for _, r := range byName[len(byName)-1].Rows {
		names = append(names, r.Name)
	}
	if !reflect.DeepEqual(names, []string{"beta-live", "Charlie", "delta"}) {
		t.Errorf("names %v", names)
	}
	last := s.Sections(SessionQuery{Sort: SortCreatedOldest, NeedsMeFirst: true})
	if last[len(last)-1].Rows[0].SessionID != "d" {
		t.Errorf("needsMeFirst: %v", ids(last[len(last)-1].Rows))
	}
	g := s.Sections(SessionQuery{GroupByCwd: true})
	if g[0].Title != "Starred" || len(g) != 4 {
		t.Errorf("groups: %d first=%q", len(g), g[0].Title)
	}
	if g2 := s.Sections(SessionQuery{GroupByCwd: true, NeedsMeFirst: true}); g2[1].Title != "/w/delta" || g2[1].Kind != SectionCwd || g2[1].Key != "/w/delta" {
		t.Errorf("group needsMeFirst: %+v", g2[1])
	}
	if got := ids(s.StarredShortcuts(9)); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("shortcuts %v", got)
	}
}

func TestFuzzy(t *testing.T) {
	s := mkStore(time.Now())
	if got := s.FlatRows(SessionQuery{Search: "alp"}); len(got) == 0 || got[0].SessionID != "a" {
		t.Errorf("alp: %v", ids(got))
	}
	if got := ids(s.FlatRows(SessionQuery{Search: "wbt"})); !reflect.DeepEqual(got, []string{"b"}) { // cwd /w/beta subsequence
		t.Errorf("wbt: %v", got)
	}
	if got := s.FlatRows(SessionQuery{Search: "zzz"}); len(got) != 0 {
		t.Errorf("zzz: %v", ids(got))
	}
	loose, _ := FuzzyScore("abc", "a_b_c")
	tight, _ := FuzzyScore("abc", "abc")
	if loose >= tight {
		t.Errorf("loose %d >= tight %d", loose, tight)
	}
	if _, ok := FuzzyScore("x", "abc"); ok {
		t.Error("no match expected")
	}
}

// Claude writes status "waiting" (+ waitingFor) during permission prompts; the Swift port showed those as Done.
func TestWaitingStatusAndHookPrecedence(t *testing.T) {
	base := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)
	live := func(status string, statusUpdated time.Time) LiveSession {
		return LiveSession{Pid: 1, SessionID: "s", Cwd: "/x", StartedAt: base.Add(-time.Hour), Status: status, WaitingFor: "approve Bash", StatusUpdatedAt: statusUpdated}
	}
	hook := func(st SessionState, at time.Time) map[string]HookInfo {
		return map[string]HookInfo{"s": {st, at, "e"}}
	}
	tab := []struct {
		name  string
		l     LiveSession
		hooks map[string]HookInfo
		want  SessionState
	}{
		{"busy", live("busy", base), nil, StateWorking},
		{"waiting -> needsApproval", live("waiting", base), nil, StateNeedsApproval},
		{"idle", live("idle", base), nil, StateDone},
		{"unknown -> done", live("zzz", base), nil, StateDone},
		{"empty -> done", live("", base), nil, StateDone},
		{"hook older than status loses (waiting)", live("waiting", base), hook(StateDone, base.Add(-time.Second)), StateNeedsApproval},
		{"hook older than status loses (busy)", live("busy", base), hook(StateDone, base.Add(-time.Second)), StateWorking},
		{"hook equal to status wins", live("waiting", base), hook(StateWorking, base), StateWorking},
		{"hook newer wins", live("waiting", base), hook(StateDone, base.Add(time.Second)), StateDone},
		{"hook ended never overrides", live("busy", base), hook(StateEnded, base.Add(time.Second)), StateWorking},
		{"no statusUpdatedAt: falls back to startedAt, newer hook wins", live("busy", time.Time{}), hook(StateNeedsApproval, base.Add(-time.Minute)), StateNeedsApproval},
		{"no statusUpdatedAt: hook before start loses", live("busy", time.Time{}), hook(StateDone, base.Add(-2*time.Hour)), StateWorking},
	}
	for _, c := range tab {
		t.Run(c.name, func(t *testing.T) {
			s := SessionStore{Live: []LiveSession{c.l}, HookStates: c.hooks}
			r := s.AllRows()[0]
			if r.State != c.want {
				t.Errorf("state = %v, want %v", r.State, c.want)
			}
			if c.want == StateNeedsApproval && c.l.IsWaiting() && r.WaitingFor != "approve Bash" {
				t.Errorf("waitingFor = %q", r.WaitingFor)
			}
		})
	}
}

func TestWaitingFixtureShowsNeedsApproval(t *testing.T) {
	l, _ := ParseLiveSession(readFile(t, "testdata/live-session-waiting.json"), 0)
	s := SessionStore{Live: []LiveSession{l}}
	if got := s.AllRows()[0]; got.State != StateNeedsApproval || got.WaitingFor != "approve Bash" {
		t.Errorf("%+v", got)
	}
	if got := s.FlatRows(SessionQuery{Filter: FilterNeedsApproval}); len(got) != 1 {
		t.Errorf("needsApproval filter: %d", len(got))
	}
}
