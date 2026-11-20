package core

import (
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func TestParsesRealShapeAndIgnoresUnknown(t *testing.T) {
	s, ok := ParseLiveSession(readFile(t, fixture(t, "live-session.json")), 0)
	if !ok {
		t.Fatal("parse failed")
	}
	if s.Pid != 99999 || s.Status != "busy" || !s.IsBusy() || !s.IsNameDerived() || s.Cwd != "/tmp/proj" {
		t.Errorf("unexpected: %+v", s)
	}
	if s.StartedAt.UnixMilli() != 1793787218385 {
		t.Errorf("startedAt = %v", s.StartedAt.UnixMilli())
	}
	if s.StatusState() != StateWorking {
		t.Errorf("state %v", s.StatusState())
	}
}

func TestParseTolerance(t *testing.T) {
	cases := []struct {
		name string
		json string
		fb   int
		ok   bool
		pid  int
	}{
		{"missing sessionId", `{"pid":1}`, 0, false, 0},
		{"empty sessionId", `{"pid":1,"sessionId":""}`, 0, false, 0},
		{"pid from filename", `{"sessionId":"a"}`, 42, true, 42},
		{"no pid anywhere", `{"sessionId":"a"}`, 0, false, 0},
		{"garbage", `garbage`, 5, false, 0},
		{"not an object", `[1]`, 5, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, ok := ParseLiveSession([]byte(c.json), c.fb)
			if ok != c.ok || s.Pid != c.pid {
				t.Errorf("ok=%v pid=%d", ok, s.Pid)
			}
		})
	}
}

func TestDropsDeadPidsAndJunk(t *testing.T) {
	d := t.TempDir()
	j := string(readFile(t, fixture(t, "live-session.json")))
	writeFile(t, filepath.Join(d, "99999.json"), j)
	writeFile(t, filepath.Join(d, "1.json"), j) // alive per stub
	writeFile(t, filepath.Join(d, "5.json"), "garbage")
	writeFile(t, filepath.Join(d, "14727.abc.key"), "k")
	if got := ReadLiveSessions(d, func(p int) bool { return p == 1 }); len(got) != 0 {
		t.Errorf("file contents say pid 99999 (dead per stub): got %d", len(got))
	}
	if got := ReadLiveSessions(d, func(int) bool { return true }); len(got) != 2 {
		t.Errorf("want 2, got %d", len(got))
	}
	if got := ReadLiveSessions(d, nil); len(got) != 0 {
		t.Errorf("real probe: 99999 not running, got %d", len(got))
	}
	if got := ReadLiveSessions(filepath.Join(d, "missing"), nil); got == nil || len(got) != 0 {
		t.Errorf("missing dir must give empty non-nil slice, got %#v", got)
	}
}

func TestWatcherPublishes(t *testing.T) {
	d := t.TempDir()
	w := NewLiveSessionWatcher(d, 200*time.Millisecond, func(int) bool { return true })
	w.Start()
	next := func() []LiveSession {
		select {
		case v, ok := <-w.Updates():
			if !ok {
				t.Fatal("channel closed")
			}
			return v
		case <-time.After(5 * time.Second):
			t.Fatal("timeout waiting for update")
		}
		return nil
	}
	if first := next(); first == nil || len(first) != 0 {
		t.Fatalf("first update should be empty non-nil, got %#v", first)
	}
	writeFile(t, filepath.Join(d, "99999.json"), string(readFile(t, fixture(t, "live-session.json"))))
	var got []LiveSession
	for len(got) == 0 {
		got = next()
	}
	if got[0].SessionID != "11111111-1111-4111-8111-111111111111" {
		t.Errorf("got %+v", got[0])
	}
	w.Stop()
	w.Stop() // idempotent
	if _, ok := <-w.Updates(); ok {
		// drain a possibly buffered value, then it must be closed
		if _, ok := <-w.Updates(); ok {
			t.Error("updates not closed after Stop")
		}
	}
}

func TestWatcherPollCatchesDeadPid(t *testing.T) {
	d := t.TempDir()
	writeFile(t, filepath.Join(d, "7.json"), `{"pid":7,"sessionId":"a"}`)
	alive := make(chan bool, 1)
	alive <- true
	cur := true
	probe := func(int) bool {
		select {
		case v := <-alive:
			cur = v
		default:
		}
		return cur
	}
	w := NewLiveSessionWatcher(d, 50*time.Millisecond, probe)
	w.Start()
	defer w.Stop()
	if got := <-w.Updates(); len(got) != 1 {
		t.Fatalf("want 1 live, got %d", len(got))
	}
	alive <- false // no file event happens: only the poll can notice
	select {
	case got := <-w.Updates():
		if len(got) != 0 {
			t.Errorf("want empty, got %d", len(got))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("poll fallback did not publish")
	}
}

func TestWaitingStatusFixture(t *testing.T) {
	s, ok := ParseLiveSession(readFile(t, filepath.Join("testdata", "live-session-waiting.json")), 0)
	if !ok {
		t.Fatal("parse failed")
	}
	if s.Status != "waiting" || s.WaitingFor != "approve Bash" || !s.IsWaiting() || s.IsBusy() {
		t.Errorf("unexpected: %+v", s)
	}
	if s.StatusState() != StateNeedsApproval {
		t.Errorf("state = %v", s.StatusState())
	}
	// non-string waitingFor is kept as compact JSON rather than dropped
	s2, _ := ParseLiveSession([]byte(`{"pid":1,"sessionId":"x","status":"waiting","waitingFor":{"tool":"Bash"}}`), 0)
	if s2.WaitingFor != `{"tool":"Bash"}` {
		t.Errorf("waitingFor = %q", s2.WaitingFor)
	}
}

func TestStatusStateMapping(t *testing.T) {
	cases := map[string]SessionState{
		"busy": StateWorking, "waiting": StateNeedsApproval, "idle": StateDone, "": StateDone, "weird": StateDone,
	}
	keys := make([]string, 0)
	for k := range cases {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if got := (LiveSession{Status: k}).StatusState(); got != cases[k] {
			t.Errorf("status %q -> %v, want %v", k, got, cases[k])
		}
	}
}
