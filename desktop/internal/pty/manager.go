// Package pty hosts child processes on pseudo-terminals (Unix pty / Windows
// ConPTY via go-pty) and streams their raw bytes to the frontend over a
// loopback-only WebSocket server guarded by a per-run random token.
//
// Wire protocol, one WebSocket per pane id at ws://127.0.0.1:<port>/ws/<id>?token=<t>:
//   - server -> client binary frames: raw pty output
//   - server -> client text frame:    {"type":"exit","code":N} just before close
//   - client -> server binary frames: raw input written to the pty
//   - client -> server text frame:    {"type":"resize","cols":N,"rows":N}
package pty

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	gopty "github.com/aymanbagabas/go-pty"
	"github.com/coder/websocket"
)

// maxBacklog caps output buffered while no WebSocket is attached (the shell
// prompt usually appears before the frontend has connected).
const maxBacklog = 1 << 20

// ExitFunc is invoked once per session after the process exited and all of
// its output was delivered. code is -1 when unknown (e.g. killed by signal).
type ExitFunc func(id string, code int)

// Manager owns all pty sessions and the WebSocket server.
type Manager struct {
	token  string
	ln     net.Listener
	srv    *http.Server
	onExit ExitFunc

	mu       sync.Mutex
	sessions map[string]*session
}

type session struct {
	id   string
	pty  gopty.Pty
	cmd  *gopty.Cmd
	done chan struct{} // closed after exit callback

	mu      sync.Mutex // guards conn, backlog, exited, code
	conn    *websocket.Conn
	backlog []byte
	exited  bool
	code    int
}

// NewManager starts the loopback WebSocket server. onExit may be nil.
func NewManager(onExit ExitFunc) (*Manager, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	var tok [24]byte
	if _, err := rand.Read(tok[:]); err != nil {
		ln.Close()
		return nil, err
	}
	m := &Manager{
		token:    hex.EncodeToString(tok[:]),
		ln:       ln,
		onExit:   onExit,
		sessions: map[string]*session{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws/", m.handleWS)
	m.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := m.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("pty ws server", "err", err)
		}
	}()
	return m, nil
}

// Addr returns the "127.0.0.1:port" the server listens on.
func (m *Manager) Addr() string { return m.ln.Addr().String() }

// URL returns the WebSocket URL (including token) for pane id.
func (m *Manager) URL(id string) string {
	return fmt.Sprintf("ws://%s/ws/%s?token=%s", m.Addr(), id, m.token)
}

// Close kills all sessions and stops the server.
func (m *Manager) Close() error {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Kill(id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return m.srv.Shutdown(ctx)
}

// Start spawns argv in cwd on a new pty registered under id. A nil env means
// os.Environ(); TERM/COLORTERM are defaulted if absent.
func (m *Manager) Start(id, cwd string, argv, env []string, cols, rows int) error {
	if id == "" || strings.ContainsAny(id, "/?# ") {
		return fmt.Errorf("pty: invalid id %q", id)
	}
	if len(argv) == 0 {
		return gopty.ErrInvalidCommand
	}
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	m.mu.Lock()
	_, dup := m.sessions[id]
	m.mu.Unlock()
	if dup {
		return fmt.Errorf("pty: session %q already exists", id)
	}

	p, err := gopty.New()
	if err != nil {
		return err
	}
	if err := p.Resize(cols, rows); err != nil {
		p.Close()
		return err
	}
	cmd := p.Command(argv[0], argv[1:]...)
	cmd.Dir = cwd
	cmd.Env = withTermDefaults(env)
	if err := cmd.Start(); err != nil {
		p.Close()
		return err
	}
	s := &session{id: id, pty: p, cmd: cmd, done: make(chan struct{}), code: -1}
	m.mu.Lock()
	m.sessions[id] = s
	m.mu.Unlock()

	readDone := make(chan struct{})
	go func() { defer close(readDone); s.pump() }()
	go func() {
		werr := cmd.Wait()
		code := 0
		var ee *exec.ExitError
		if errors.As(werr, &ee) {
			code = ee.ExitCode()
		} else if werr != nil {
			code = -1
		}
		// Let the reader drain remaining output (EOF/EIO on Unix); on Windows
		// the ConPTY must be closed to unblock it.
		select {
		case <-readDone:
		case <-time.After(300 * time.Millisecond):
		}
		p.Close()
		<-readDone
		s.finish(code)
		m.mu.Lock()
		delete(m.sessions, id)
		m.mu.Unlock()
		if m.onExit != nil {
			m.onExit(id, code)
		}
		close(s.done)
	}()
	return nil
}

// Environment inherited from a launching terminal/agent that must not leak into our panes: a claude started
// with CLAUDE_CODE_CHILD_SESSION set runs as a child session and turns transcript saving off.
var launcherExact = map[string]bool{
	"CLAUDECODE": true, "CLAUDE_PID": true, "CLAUDE_CODE_ENTRYPOINT": true, "CLAUDE_CODE_CHILD_SESSION": true,
	"CLAUDE_CODE_SESSION_ID": true, "CLAUDE_CODE_SESSION_ATTENDED": true, "CLAUDE_CODE_EXECPATH": true,
	"CLAUDE_CODE_MESSAGING_SOCKET": true, "CLAUDE_CODE_MESSAGING_TOKEN": true, "AI_AGENT": true, "NODE_OPTIONS": true,
	"TERM": true, "TERMINFO": true, "TERM_PROGRAM": true, "TERM_PROGRAM_VERSION": true,
}

func leaksFromLauncher(k string) bool {
	return launcherExact[k] || strings.HasPrefix(k, "CMUX_") || strings.HasPrefix(k, "GHOSTTY_")
}

func withTermDefaults(env []string) []string {
	if env == nil {
		env = os.Environ()
	}
	out := make([]string, 0, len(env)+2)
	for _, e := range env {
		if k, _, _ := strings.Cut(e, "="); !leaksFromLauncher(k) {
			out = append(out, e)
		}
	}
	has := func(k string) bool {
		for _, e := range out {
			if strings.HasPrefix(e, k+"=") {
				return true
			}
		}
		return false
	}
	if !has("TERM") {
		out = append(out, "TERM=xterm-256color")
	}
	if !has("COLORTERM") {
		out = append(out, "COLORTERM=truecolor")
	}
	return out
}

func (m *Manager) get(id string) (*session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, fmt.Errorf("pty: no session %q", id)
	}
	return s, nil
}

// Resize changes the pty window size.
func (m *Manager) Resize(id string, cols, rows int) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	if cols <= 0 || rows <= 0 || cols > 10000 || rows > 10000 {
		return fmt.Errorf("pty: bad size %dx%d", cols, rows)
	}
	return s.pty.Resize(cols, rows)
}

// Write sends input bytes to the pty as if typed.
func (m *Manager) Write(id string, data []byte) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	_, err = s.pty.Write(data)
	return err
}

// Kill terminates the process of session id. The exit callback still fires.
func (m *Manager) Kill(id string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	if s.cmd.Process != nil {
		return s.cmd.Process.Kill()
	}
	return nil
}

// pump copies pty output to the attached websocket, or the backlog.
func (s *session) pump() {
	buf := make([]byte, 64*1024)
	for {
		n, err := s.pty.Read(buf)
		if n > 0 {
			s.emit(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

func (s *session) emit(b []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		s.appendBacklog(b)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.conn.Write(ctx, websocket.MessageBinary, b); err != nil {
		s.conn = nil // client went away; buffer for the next attach
		s.appendBacklog(b)
	}
}

func (s *session) appendBacklog(b []byte) {
	s.backlog = append(s.backlog, b...)
	if over := len(s.backlog) - maxBacklog; over > 0 {
		s.backlog = append([]byte(nil), s.backlog[over:]...)
	}
}

func (s *session) finish(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.exited, s.code = true, code
	if s.conn != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		msg, _ := json.Marshal(map[string]any{"type": "exit", "code": code})
		_ = s.conn.Write(ctx, websocket.MessageText, msg)
		go s.conn.Close(websocket.StatusNormalClosure, "exit") // handshake may block on a stalled peer
		s.conn = nil
	}
}

// attach makes c the active client, replacing any previous one.
func (s *session) attach(c *websocket.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		_ = s.conn.Close(websocket.StatusPolicyViolation, "replaced")
		s.conn = nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if len(s.backlog) > 0 {
		if err := c.Write(ctx, websocket.MessageBinary, s.backlog); err != nil {
			return false
		}
		s.backlog = nil
	}
	if s.exited {
		msg, _ := json.Marshal(map[string]any{"type": "exit", "code": s.code})
		_ = c.Write(ctx, websocket.MessageText, msg)
		go c.Close(websocket.StatusNormalClosure, "exit")
		return false
	}
	s.conn = c
	return true
}

func (s *session) detach(c *websocket.Conn) {
	s.mu.Lock()
	if s.conn == c {
		s.conn = nil
	}
	s.mu.Unlock()
}

type control struct {
	Type string `json:"type"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

func (m *Manager) handleWS(w http.ResponseWriter, r *http.Request) {
	tok := r.URL.Query().Get("token")
	if subtle.ConstantTimeCompare([]byte(tok), []byte(m.token)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/ws/")
	s, err := m.get(id)
	if err != nil {
		http.Error(w, "no such pane", http.StatusNotFound)
		return
	}
	// The webview origin (wails://wails, http://localhost:34115 in dev) never
	// matches 127.0.0.1:port; the secret token is the authentication.
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	c.SetReadLimit(1 << 20)
	if !s.attach(c) {
		return
	}
	defer s.detach(c)
	for {
		typ, data, err := c.Read(r.Context())
		if err != nil {
			return
		}
		switch typ {
		case websocket.MessageBinary:
			if _, err := s.pty.Write(data); err != nil && !errors.Is(err, io.EOF) {
				slog.Debug("pty write", "id", id, "err", err)
			}
		case websocket.MessageText:
			var ctl control
			if json.Unmarshal(data, &ctl) == nil && ctl.Type == "resize" {
				if err := m.Resize(id, ctl.Cols, ctl.Rows); err != nil {
					slog.Debug("pty resize", "id", id, "err", err)
				}
			}
		}
	}
}
