package core

import (
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

// SessionRow is one merged (live + history + hooks + stars) session. Zero times are "unset"; Pid 0 = not live.
type SessionRow struct {
	SessionID      string        `json:"sessionId"`
	Name           string        `json:"name"`
	Cwd            string        `json:"cwd,omitempty"`
	State          SessionState  `json:"state"`
	IsLive         bool          `json:"isLive"`
	IsStarred      bool          `json:"isStarred"`
	Pid            int           `json:"pid,omitempty"`
	Started        time.Time     `json:"started,omitzero"` // process start for live sessions (resume time), else transcript start
	Created        time.Time     `json:"created,omitzero"` // first transcript entry: when the session was really created
	LastActivity   time.Time     `json:"lastActivity,omitzero"`
	PermissionMode string        `json:"permissionMode,omitempty"` // live sessions only
	WaitingFor     string        `json:"waitingFor,omitempty"`
	History        *HistoryEntry `json:"history,omitempty"`
	Live           *LiveSession  `json:"live,omitempty"`
}

type SessionScope string
type SessionFilter string
type SessionSort string

const (
	ScopeLive    SessionScope = "live"
	ScopeHistory SessionScope = "history"
	ScopeAll     SessionScope = "all"

	FilterAll           SessionFilter = "all"
	FilterStarred       SessionFilter = "starred"
	FilterWorking       SessionFilter = "working"
	FilterNeedsApproval SessionFilter = "needsApproval"
	FilterDone          SessionFilter = "done"

	SortName          SessionSort = "name"
	SortCreatedNewest SessionSort = "createdNewest"
	SortCreatedOldest SessionSort = "createdOldest"
	SortLastActivity  SessionSort = "lastActivity"
)

// ParseSavedSort maps values saved by older builds (sorted by process start, which a resume resets).
func ParseSavedSort(s string) (SessionSort, bool) {
	switch SessionSort(s) {
	case "startedNewest":
		return SortCreatedNewest, true
	case "startedOldest":
		return SortCreatedOldest, true
	case SortName, SortCreatedNewest, SortCreatedOldest, SortLastActivity:
		return SessionSort(s), true
	}
	return "", false
}

// SessionQuery: empty Scope/Filter/Sort mean all/all/lastActivity.
type SessionQuery struct {
	Scope        SessionScope  `json:"scope"`
	Filter       SessionFilter `json:"filter"`
	Sort         SessionSort   `json:"sort"`
	Search       string        `json:"search"`
	GroupByCwd   bool          `json:"groupByCwd"`
	NeedsMeFirst bool          `json:"needsMeFirst"`
	// KeepInLive: not live, but still shown in the Live scope (e.g. sessions open in burrow at last quit).
	KeepInLive []string `json:"keepInLive"`
}

type SectionKind string

const (
	SectionStarred SectionKind = "starred"
	SectionCwd     SectionKind = "cwd"
	SectionFlat    SectionKind = "flat"
)

type SessionSection struct {
	Kind  SectionKind  `json:"kind"`
	Key   string       `json:"key"` // cwd for SectionCwd, else ""
	ID    string       `json:"id"`  // stable across star toggles
	Title string       `json:"title"`
	Rows  []SessionRow `json:"rows"`
}

func section(kind SectionKind, key, title string, rows []SessionRow) SessionSection {
	return SessionSection{Kind: kind, Key: key, ID: string(kind) + ":" + key, Title: title, Rows: rows}
}

// SessionStore is a pure value merge of live + history + hook events + stars. Callers fill the fields
// and call AllRows/Sections; nothing is cached.
type SessionStore struct {
	Live       []LiveSession       `json:"live"`
	History    []HistoryEntry      `json:"history"`
	HookStates map[string]HookInfo `json:"hookStates"`
	HookModes  map[string]ModeInfo `json:"hookModes"`
	// ScreenModes: mode read from the footer of sessions burrow hosts; live, so it beats hooks and transcript.
	ScreenModes map[string]string `json:"screenModes"`
	Stars       map[string]bool   `json:"stars"`
}

// sessionState decides the display state of a live session. The status file wins by default
// (busy -> working, waiting -> needsApproval, else done). A hook state (other than ended) overrides it
// only if the hook is at least as new as the status: hook.ts >= statusUpdatedAt, or, when the file has no
// statusUpdatedAt, hook.ts >= startedAt (the old Swift rule).
func sessionState(l LiveSession, hook HookInfo, hasHook bool) SessionState {
	state := l.StatusState()
	if hasHook && hook.State != StateEnded {
		floor := l.StatusUpdatedAt
		if floor.IsZero() {
			floor = l.StartedAt
		}
		if !hook.Ts.Before(floor) {
			state = hook.State
		}
	}
	return state
}

func (s SessionStore) AllRows() []SessionRow {
	liveBy := map[string]LiveSession{}
	for _, l := range s.Live { // if two pids share a sessionId keep the most recently updated
		if o, ok := liveBy[l.SessionID]; ok && !o.UpdatedAt.Before(l.UpdatedAt) {
			continue
		}
		liveBy[l.SessionID] = l
	}
	histBy := map[string]HistoryEntry{}
	for _, h := range s.History {
		if o, ok := histBy[h.SessionID]; ok && !o.LastTimestamp.Before(h.LastTimestamp) {
			continue
		}
		histBy[h.SessionID] = h
	}
	ids := map[string]bool{}
	for id := range liveBy {
		ids[id] = true
	}
	for id := range histBy {
		ids[id] = true
	}
	rows := make([]SessionRow, 0, len(ids))
	for sid := range ids {
		l, isLive := liveBy[sid]
		h, hasH := histBy[sid]
		hook, hasHook := s.HookStates[sid]
		state := StateEnded
		if isLive {
			state = sessionState(l, hook, hasHook)
		}
		cwd := l.Cwd
		if cwd == "" {
			cwd = h.Cwd
		}
		// Hooks report the mode on every event; the transcript only at each prompt. Newest wins.
		mode := ""
		if isLive {
			if sm, ok := s.ScreenModes[sid]; ok {
				mode = sm
			} else if hm, ok := s.HookModes[sid]; ok && !hm.Ts.Before(h.LastTimestamp) {
				mode = hm.Mode
			} else if h.PermissionMode != "" {
				mode = h.PermissionMode
			} else {
				mode = hm.Mode
			}
		}
		row := SessionRow{
			SessionID: sid, Name: displayName(l, isLive, h, hasH, cwd), Cwd: cwd, State: state, IsLive: isLive,
			IsStarred: s.Stars[sid], PermissionMode: mode,
			Started: firstTime(l.StartedAt, h.FirstTimestamp), Created: firstTime(h.FirstTimestamp, l.StartedAt),
			LastActivity: maxTime(l.StatusUpdatedAt, l.UpdatedAt, h.LastTimestamp, hook.Ts),
		}
		if isLive {
			lc := l
			row.Pid, row.Live = l.Pid, &lc
			if state == StateNeedsApproval && l.IsWaiting() {
				row.WaitingFor = l.WaitingFor
			}
		}
		if hasH {
			hc := h
			row.History = &hc
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].SessionID < rows[j].SessionID })
	return rows
}

func firstTime(ts ...time.Time) time.Time {
	for _, t := range ts {
		if !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}

func maxTime(ts ...time.Time) time.Time {
	var m time.Time
	for _, t := range ts {
		if t.After(m) {
			m = t
		}
	}
	return m
}

func displayName(l LiveSession, isLive bool, h HistoryEntry, hasH bool, cwd string) string {
	if isLive && l.Name != "" && !l.IsNameAutoGenerated() { // user-set name
		return l.Name
	}
	if hasH && h.CustomTitle != "" {
		return h.CustomTitle
	}
	if hasH && h.AITitle != "" { // beats "empty-2e"
		return h.AITitle
	}
	if isLive && l.Name != "" {
		return l.Name
	}
	if hasH && h.Title != "" {
		return h.Title
	}
	if cwd != "" {
		return filepath.Base(cwd)
	}
	id := l.SessionID
	if id == "" {
		id = h.SessionID
	}
	if id == "" {
		return "?"
	}
	return string([]rune(id)[:min(8, len([]rune(id)))])
}

// Sections filters, searches, sorts and groups. Never nil; each section's Rows is non-nil.
func (s SessionStore) Sections(q SessionQuery) []SessionSection {
	if q.Scope == "" {
		q.Scope = ScopeAll
	}
	if q.Filter == "" {
		q.Filter = FilterAll
	}
	if q.Sort == "" {
		q.Sort = SortLastActivity
	}
	keep := map[string]bool{}
	for _, id := range q.KeepInLive {
		keep[id] = true
	}
	rows := []SessionRow{}
	for _, r := range s.AllRows() {
		switch q.Scope {
		case ScopeLive:
			if !(r.IsLive || r.IsStarred || keep[r.SessionID]) {
				continue
			}
		case ScopeHistory:
			if r.IsLive {
				continue
			}
		}
		ok := true
		switch q.Filter {
		case FilterStarred:
			ok = r.IsStarred
		case FilterWorking:
			ok = r.State == StateWorking
		case FilterNeedsApproval:
			ok = r.State == StateNeedsApproval
		case FilterDone:
			ok = r.State == StateDone
		}
		if ok {
			rows = append(rows, r)
		}
	}
	search := strings.Trim(q.Search, " \t")
	score := map[string]int{}
	if search != "" {
		kept := rows[:0]
		for _, r := range rows {
			sc := -1
			if v, ok := FuzzyScore(search, r.Name); ok {
				sc = v
			}
			if v, ok := FuzzyScore(search, r.Cwd); ok && v-5 > sc {
				sc = v - 5
			}
			if sc >= 0 {
				score[r.SessionID] = sc
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	sort.SliceStable(rows, func(i, j int) bool { return less(rows[i], rows[j], q.Sort, score, search != "") })
	if q.NeedsMeFirst {
		rows = stable(rows, func(r SessionRow) bool { return r.State == StateNeedsApproval })
	}

	sections := []SessionSection{}
	var starred, rest []SessionRow
	for _, r := range rows {
		if r.IsStarred {
			starred = append(starred, r)
		} else {
			rest = append(rest, r)
		}
	}
	if len(starred) > 0 {
		sections = append(sections, section(SectionStarred, "", "Starred", starred))
	}
	if q.GroupByCwd {
		order := []string{}
		by := map[string][]SessionRow{}
		for _, r := range rest {
			if _, ok := by[r.Cwd]; !ok {
				order = append(order, r.Cwd)
			}
			by[r.Cwd] = append(by[r.Cwd], r)
		}
		if q.NeedsMeFirst {
			order = stable(order, func(k string) bool {
				for _, r := range by[k] {
					if r.State == StateNeedsApproval {
						return true
					}
				}
				return false
			})
		}
		for _, k := range order {
			title := k
			if k == "" {
				title = "(unknown)"
			}
			sections = append(sections, section(SectionCwd, k, title, by[k]))
		}
	} else if len(rest) > 0 {
		sections = append(sections, section(SectionFlat, "", "Sessions", rest))
	}
	return sections
}

// FlatRows is the visible order (what up/down and the number shortcuts navigate). Never nil.
func (s SessionStore) FlatRows(q SessionQuery) []SessionRow {
	out := []SessionRow{}
	for _, sec := range s.Sections(q) {
		out = append(out, sec.Rows...)
	}
	return out
}

// StarredShortcuts returns starred sessions in display order for the number shortcuts. Never nil.
func (s SessionStore) StarredShortcuts(limit int) []SessionRow {
	out := []SessionRow{}
	for _, r := range s.AllRows() {
		if r.IsStarred {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].SessionID < out[j].SessionID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func stable[T any](a []T, pred func(T) bool) []T {
	out := make([]T, 0, len(a))
	for _, x := range a {
		if pred(x) {
			out = append(out, x)
		}
	}
	for _, x := range a {
		if !pred(x) {
			out = append(out, x)
		}
	}
	return out
}

func less(a, b SessionRow, s SessionSort, score map[string]int, searching bool) bool {
	if searching {
		x, ok1 := score[a.SessionID]
		y, ok2 := score[b.SessionID]
		if ok1 && ok2 && x != y {
			return x > y
		}
	}
	// d: ok=false means tie.
	d := func(x, y time.Time, desc bool) (less, ok bool) {
		switch {
		case !x.IsZero() && !y.IsZero():
			if x.Equal(y) {
				return false, false
			}
			if desc {
				return x.After(y), true
			}
			return x.Before(y), true
		case x.IsZero() && y.IsZero():
			return false, false
		case y.IsZero():
			return true, true
		}
		return false, true
	}
	var primary, ok bool
	switch s {
	case SortName:
		an, bn := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if an != bn {
			primary, ok = an < bn, true
		}
	case SortCreatedNewest:
		primary, ok = d(a.Created, b.Created, true)
	case SortCreatedOldest:
		primary, ok = d(a.Created, b.Created, false)
	default:
		primary, ok = d(a.LastActivity, b.LastActivity, true)
	}
	if ok {
		return primary
	}
	return a.SessionID < b.SessionID
}

// FuzzyScore is a subsequence matcher: higher is better, ok=false = no match. Case-insensitive.
func FuzzyScore(query, text string) (int, bool) {
	q, t := []rune(strings.ToLower(query)), []rune(strings.ToLower(text))
	if len(q) == 0 {
		return 0, true
	}
	qi, score, prev := 0, 0, -2
	isWord := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsNumber(r)
	}
	for i, c := range t {
		if qi < len(q) && c == q[qi] {
			score++
			if i == prev+1 {
				score += 4 // consecutive
			}
			if i == 0 || !isWord(t[i-1]) {
				score += 6 // word start
			}
			prev = i
			qi++
		}
	}
	if qi != len(q) {
		return 0, false
	}
	if strings.Contains(strings.ToLower(text), strings.ToLower(query)) {
		score += 10 // exact substring bonus
	}
	return score - len(t)/20, true
}
