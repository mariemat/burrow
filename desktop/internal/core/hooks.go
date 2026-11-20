package core

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// HookEvent is one line in events.jsonl. Compact on purpose.
type HookEvent struct {
	Ts               float64 `json:"ts"` // ms since epoch
	SessionID        string  `json:"sessionId"`
	Event            string  `json:"event"` // hook_event_name
	Cwd              string  `json:"cwd,omitempty"`
	Tool             string  `json:"tool,omitempty"`
	NotificationType string  `json:"notificationType,omitempty"`
	Message          string  `json:"message,omitempty"`
	Ppid             int     `json:"ppid,omitempty"`
	PermissionMode   string  `json:"permissionMode,omitempty"` // default, plan, acceptEdits, auto, bypassPermissions
}

const maxEventsFileBytes = 4 << 20

// MakeHookEvent turns Claude's hook stdin JSON into a compact event. ok=false if unusable.
func MakeHookEvent(stdin []byte, now time.Time, ppid int) (HookEvent, bool) {
	var o map[string]any
	if json.Unmarshal(stdin, &o) != nil {
		return HookEvent{}, false
	}
	sid, ok1 := o["session_id"].(string)
	name, ok2 := o["hook_event_name"].(string)
	if !ok1 || !ok2 {
		return HookEvent{}, false
	}
	str := func(k string) string { s, _ := o[k].(string); return s }
	msg := str("message")
	if utf8.RuneCountInString(msg) > 240 {
		msg = string([]rune(msg)[:240])
	}
	return HookEvent{
		Ts: float64(now.UnixMilli()), SessionID: sid, Event: name, Cwd: str("cwd"), Tool: str("tool_name"),
		NotificationType: str("notification_type"), Message: msg, Ppid: ppid, PermissionMode: str("permission_mode"),
	}, true
}

// AppendHookEvent does a single O_APPEND write and rotates (to .old) when the file is large.
func AppendHookEvent(ev HookEvent, file string) error {
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	if st, err := os.Stat(file); err == nil && st.Size() > maxEventsFileBytes {
		_ = os.Rename(file, file+".old")
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(line)
	return err
}

// RecordHook parses stdin and appends the event; unusable input is ignored.
func RecordHook(stdin []byte, file string, now time.Time, ppid int) {
	if ev, ok := MakeHookEvent(stdin, now, ppid); ok {
		_ = AppendHookEvent(ev, file)
	}
}

// RunHook is the body of the burrow-hook executable: stdin -> <appdata>/events.jsonl. Never fails.
func RunHook(stdin io.Reader, p Paths, ppid int) {
	data, _ := io.ReadAll(stdin)
	RecordHook(data, p.EventsFile(), time.Now(), ppid)
}

// FooterMode parsing: the permission mode shown in Claude's footer (`⏵⏵ auto mode on (shift+tab to cycle)`).
// Shift-tab fires no hook and writes nothing to the transcript, so the screen is the only live source.
var footerPhrases = []struct{ phrase, mode string }{
	{"manual mode on", "default"}, {"plan mode on", "plan"}, {"accept edits on", "acceptEdits"},
	{"auto mode on", "auto"}, {"bypass permissions on", "bypassPermissions"},
}

// ParseFooterMode scans the last `lines` non-empty lines bottom-up. A phrase only counts at the start of
// a line (after the glyphs), so prose mentioning a mode does not match. "" when no footer is visible.
func ParseFooterMode(screen string, lines int) string {
	if lines <= 0 {
		lines = 8
	}
	all := strings.FieldsFunc(screen, func(r rune) bool {
		return r == '\n' || r == '\r' || r == '\v' || r == '\f' || r == '\u0085' || r == '\u2028' || r == '\u2029'
	})
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	for i := len(all) - 1; i >= 0; i-- {
		s := strings.ToLower(strings.TrimLeftFunc(all[i], func(r rune) bool { return !unicode.IsLetter(r) }))
		for _, p := range footerPhrases {
			if strings.HasPrefix(s, p.phrase) {
				return p.mode
			}
		}
	}
	return ""
}

// HookInfo / ModeInfo are the per-session results of the tracker.
type HookInfo struct {
	State SessionState `json:"state"`
	Ts    time.Time    `json:"ts"`
	Event string       `json:"event"`
}
type ModeInfo struct {
	Mode string    `json:"mode"`
	Ts   time.Time `json:"ts"`
}

// HookStateTracker maps hook events to per-session state; incremental tail of events.jsonl.
type HookStateTracker struct {
	States map[string]HookInfo `json:"states"`
	// Modes holds the latest permission mode reported by any hook event, per session.
	Modes  map[string]ModeInfo `json:"modes"`
	offset int64
	carry  []byte
}

func NewHookStateTracker() *HookStateTracker {
	return &HookStateTracker{States: map[string]HookInfo{}, Modes: map[string]ModeInfo{}}
}

// HookState maps an event to a state; ok=false when the event does not change state.
func HookState(ev HookEvent) (SessionState, bool) {
	switch ev.Event {
	case "UserPromptSubmit", "PreToolUse", "PostToolUse":
		return StateWorking, true
	case "Stop", "SessionStart", "SubagentStop":
		return StateDone, true
	case "SessionEnd":
		return StateEnded, true
	case "Notification":
		switch t := ev.NotificationType; t {
		case "idle_prompt":
			return StateDone, true
		case "permission_prompt", "elicitation_dialog", "agent_needs_input":
			return StateNeedsApproval, true
		case "":
			m := strings.ToLower(ev.Message)
			if strings.Contains(m, "permission") || strings.Contains(m, "needs your") || strings.Contains(m, "approval") {
				return StateNeedsApproval, true
			}
		}
	}
	return "", false
}

func (t *HookStateTracker) Apply(ev HookEvent) {
	ts := time.UnixMicro(int64(ev.Ts * 1000))
	if ev.PermissionMode != "" {
		if cur, ok := t.Modes[ev.SessionID]; !ok || !cur.Ts.After(ts) {
			t.Modes[ev.SessionID] = ModeInfo{ev.PermissionMode, ts}
		}
	}
	s, ok := HookState(ev)
	if !ok {
		return
	}
	if cur, ok := t.States[ev.SessionID]; ok && cur.Ts.After(ts) {
		return
	}
	t.States[ev.SessionID] = HookInfo{s, ts, ev.Event}
}

// Poll reads newly appended lines from file. Handles truncation/rotation and partial last lines.
func (t *HookStateTracker) Poll(file string) {
	f, err := os.Open(file)
	if err != nil {
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return
	}
	if st.Size() < t.offset {
		t.offset, t.carry = 0, nil
	}
	if st.Size() <= t.offset {
		return
	}
	chunk := make([]byte, st.Size()-t.offset)
	n, _ := f.ReadAt(chunk, t.offset)
	chunk = chunk[:n]
	t.offset += int64(n)
	buf := append(t.carry, chunk...)
	for {
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			break
		}
		var ev HookEvent
		if json.Unmarshal(buf[:i], &ev) == nil {
			t.Apply(ev)
		}
		buf = buf[i+1:]
	}
	t.carry = append([]byte(nil), buf...)
}
