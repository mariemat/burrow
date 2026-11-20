package pty

import (
	"bytes"
	"context"
	"encoding/json"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func newMgr(t *testing.T) (*Manager, chan int) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh")
	}
	exits := make(chan int, 8)
	m, err := NewManager(func(id string, code int) { exits <- code })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	return m, exits
}

func dial(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	c.SetReadLimit(1 << 26)
	t.Cleanup(func() { c.CloseNow() })
	return c
}

// readUntilExit collects binary output until the exit control frame.
func readUntilExit(t *testing.T, c *websocket.Conn, d time.Duration) ([]byte, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	var out bytes.Buffer
	for {
		typ, data, err := c.Read(ctx)
		if err != nil {
			return out.Bytes(), -99
		}
		if typ == websocket.MessageBinary {
			out.Write(data)
			continue
		}
		var msg struct {
			Type string `json:"type"`
			Code int    `json:"code"`
		}
		if json.Unmarshal(data, &msg) == nil && msg.Type == "exit" {
			return out.Bytes(), msg.Code
		}
	}
}

func TestEchoAndExit(t *testing.T) {
	m, exits := newMgr(t)
	if err := m.Start("p1", "", []string{"/bin/sh", "-c", "echo hi"}, nil, 80, 24); err != nil {
		t.Fatal(err)
	}
	c := dial(t, m.URL("p1"))
	out, code := readUntilExit(t, c, 5*time.Second)
	if !strings.Contains(string(out), "hi") || code != 0 {
		t.Fatalf("out=%q code=%d", out, code)
	}
	select {
	case got := <-exits:
		if got != 0 {
			t.Fatalf("exit cb code %d", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no exit callback")
	}
}

func TestInputAndResize(t *testing.T) {
	m, _ := newMgr(t)
	if err := m.Start("p2", "", []string{"/bin/sh"}, nil, 80, 24); err != nil {
		t.Fatal(err)
	}
	c := dial(t, m.URL("p2"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctl, _ := json.Marshal(control{Type: "resize", Cols: 100, Rows: 30})
	if err := c.Write(ctx, websocket.MessageText, ctl); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if err := c.Write(ctx, websocket.MessageBinary, []byte("stty size; exit 3\n")); err != nil {
		t.Fatal(err)
	}
	out, code := readUntilExit(t, c, 5*time.Second)
	if !strings.Contains(string(out), "30 100") || code != 3 {
		t.Fatalf("out=%q code=%d", out, code)
	}
	if err := m.Resize("nope", 1, 1); err == nil {
		t.Fatal("expected error for unknown id")
	}
}

func TestBadTokenAndUnknownPane(t *testing.T) {
	m, _ := newMgr(t)
	if err := m.Start("p3", "", []string{"/bin/sh", "-c", "sleep 5"}, nil, 80, 24); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, u := range []string{
		"ws://" + m.Addr() + "/ws/p3?token=bad",
		"ws://" + m.Addr() + "/ws/p3",
		strings.Replace(m.URL("p3"), "/p3?", "/missing?", 1),
	} {
		if c, _, err := websocket.Dial(ctx, u, nil); err == nil {
			c.CloseNow()
			t.Fatalf("expected rejection for %s", u)
		}
	}
	if err := m.Kill("p3"); err != nil {
		t.Fatal(err)
	}
}

func TestKillFiresExit(t *testing.T) {
	m, exits := newMgr(t)
	if err := m.Start("p4", "", []string{"/bin/sh", "-c", "sleep 30"}, nil, 80, 24); err != nil {
		t.Fatal(err)
	}
	if err := m.Kill("p4"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exits:
	case <-time.After(3 * time.Second):
		t.Fatal("no exit callback after kill")
	}
}

// TestThroughput pushes 50MB of 80-column lines through pty + WebSocket and
// logs MB/s. (Plain `yes | head` is ~1.5MB/s on macOS purely due to kernel
// tty ONLCR processing of 2-byte lines; that is not our stack.)
func TestThroughput(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	m, _ := newMgr(t)
	const n = 50_000_000
	if err := m.Start("p5", "", []string{"/bin/sh", "-c", "yes 0123456789012345678901234567890123456789012345678901234567890123456789012345678 | head -c 50000000"}, nil, 80, 24); err != nil {
		t.Fatal(err)
	}
	c := dial(t, m.URL("p5"))
	start := time.Now()
	out, code := readUntilExit(t, c, 60*time.Second)
	el := time.Since(start)
	if code != 0 || len(out) < n {
		t.Fatalf("got %d bytes code %d", len(out), code)
	}
	t.Logf("throughput: %d bytes in %v = %.1f MB/s", len(out), el, float64(len(out))/1e6/el.Seconds())
}

func TestEnvScrubsLauncherVars(t *testing.T) {
	out := withTermDefaults([]string{"HOME=/h", "CLAUDE_CODE_CHILD_SESSION=1", "CLAUDECODE=1", "GHOSTTY_RESOURCES_DIR=/x", "TERM=xterm-ghostty", "CLAUDE_EFFORT=high"})
	got := strings.Join(out, " ")
	if got != "HOME=/h CLAUDE_EFFORT=high TERM=xterm-256color COLORTERM=truecolor" {
		t.Fatalf("env = %q", got)
	}
}
