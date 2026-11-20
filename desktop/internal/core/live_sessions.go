package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"burrow/desktop/internal/platform"

	"github.com/fsnotify/fsnotify"
)

// ReadLiveSessions reads `<dir>/<pid>.json` files, dropping unparsable entries and dead pids.
// isAlive nil means platform.IsAlive. Never returns nil.
func ReadLiveSessions(dir string, isAlive func(pid int) bool) []LiveSession {
	if isAlive == nil {
		isAlive = platform.IsAlive
	}
	out := []LiveSession{}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range ents {
		n := e.Name()
		if !strings.HasSuffix(n, ".json") {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSuffix(n, ".json"))
		if err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			continue
		}
		if s, ok := ParseLiveSession(data, pid); ok && isAlive(s.Pid) {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartedAt.Before(out[j].StartedAt) })
	return out
}

// ParseLiveSession is tolerant: only a sessionId is required (pid falls back to fallbackPid, 0 = none).
func ParseLiveSession(data []byte, fallbackPid int) (LiveSession, bool) {
	var o map[string]any
	if json.Unmarshal(data, &o) != nil {
		return LiveSession{}, false
	}
	sid, _ := o["sessionId"].(string)
	if sid == "" {
		return LiveSession{}, false
	}
	pid := fallbackPid
	if f, ok := o["pid"].(float64); ok {
		pid = int(f)
	}
	if pid <= 0 {
		return LiveSession{}, false
	}
	str := func(k string) string { s, _ := o[k].(string); return s }
	ms := func(k string) time.Time {
		f, ok := o[k].(float64)
		if !ok {
			return time.Time{}
		}
		return time.UnixMilli(int64(f))
	}
	waiting := ""
	switch w := o["waitingFor"].(type) {
	case string:
		waiting = w
	case nil:
	default:
		if b, err := json.Marshal(w); err == nil {
			waiting = string(b)
		}
	}
	return LiveSession{
		Pid: pid, SessionID: sid, Cwd: str("cwd"), StartedAt: ms("startedAt"), Name: str("name"),
		NameSource: str("nameSource"), Status: str("status"), WaitingFor: waiting, UpdatedAt: ms("updatedAt"),
		StatusUpdatedAt: ms("statusUpdatedAt"), Kind: str("kind"), MessagingSocketPath: str("messagingSocketPath"),
	}, true
}

// LiveSessionWatcher watches the sessions dir with fsnotify (plus a poll to catch dead pids and
// missed events) and publishes the full live list whenever it changes.
type LiveSessionWatcher struct {
	dir          string
	pollInterval time.Duration
	isAlive      func(int) bool
	updates      chan []LiveSession

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// NewLiveSessionWatcher: pollInterval <= 0 means 3s; isAlive nil means platform.IsAlive.
func NewLiveSessionWatcher(dir string, pollInterval time.Duration, isAlive func(int) bool) *LiveSessionWatcher {
	if pollInterval <= 0 {
		pollInterval = 3 * time.Second
	}
	if isAlive == nil {
		isAlive = platform.IsAlive
	}
	return &LiveSessionWatcher{dir: dir, pollInterval: pollInterval, isAlive: isAlive, updates: make(chan []LiveSession, 1)}
}

// Updates is closed by Stop. It keeps only the newest unread list.
func (w *LiveSessionWatcher) Updates() <-chan []LiveSession { return w.updates }

func (w *LiveSessionWatcher) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cancel != nil {
		return
	}
	_ = os.MkdirAll(w.dir, 0o755)
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel, w.done = cancel, make(chan struct{})
	go w.run(ctx, w.done)
}

func (w *LiveSessionWatcher) Stop() {
	w.mu.Lock()
	cancel, done := w.cancel, w.done
	w.cancel = nil
	w.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
}

func (w *LiveSessionWatcher) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	defer close(w.updates)
	var evCh <-chan fsnotify.Event
	if fw, err := fsnotify.NewWatcher(); err == nil {
		defer fw.Close()
		if fw.Add(w.dir) == nil {
			evCh = fw.Events
		}
	}
	tick := time.NewTicker(w.pollInterval)
	defer tick.Stop()
	var last []LiveSession
	first := true
	refresh := func() {
		now := ReadLiveSessions(w.dir, w.isAlive)
		if !first && reflect.DeepEqual(now, last) {
			return
		}
		first, last = false, now
		select { // keep newest only
		case w.updates <- now:
		default:
			select {
			case <-w.updates:
			default:
			}
			select {
			case w.updates <- now:
			default:
			}
		}
	}
	refresh()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			refresh()
		case _, ok := <-evCh:
			if !ok {
				evCh = nil
				continue
			}
			refresh()
		}
	}
}
