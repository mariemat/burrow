package core

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"burrow/desktop/internal/platform"
)

// SessionWorktree is the git worktree a `claude -w` session runs in, as recorded by its transcript's
// `worktree-state` lines.
type SessionWorktree struct {
	Path       string `json:"path"`
	Branch     string `json:"branch"`
	Repo       string `json:"repo"`
	BaseCommit string `json:"baseCommit,omitempty"`
}

// WorktreeWork is what removing the worktree would throw away. Slices are never nil.
type WorktreeWork struct {
	Uncommitted []string `json:"uncommitted"` // `git status --porcelain` lines
	Commits     []string `json:"commits"`     // commits on the branch since the session started
}

func (w WorktreeWork) IsEmpty() bool { return len(w.Uncommitted) == 0 && len(w.Commits) == 0 }

var worktreeStateNeedle = []byte(`"worktree-state"`)

// ReadSessionWorktree returns the last worktree-state record of the transcript (nil when the session never
// used a worktree, or exited it: Claude then records `"worktreeSession":null`). Records naming another
// session are ignored.
func ReadSessionWorktree(transcript, sessionID string) *SessionWorktree {
	f, err := os.Open(transcript)
	if err != nil {
		return nil
	}
	defer f.Close()
	var last *SessionWorktree
	// Stream: transcripts can be gigabytes. Lines that overflow the buffer are far over the 8 KB limit anyway.
	r := bufio.NewReaderSize(f, 64<<10)
	for {
		line, rerr := r.ReadSlice('\n')
		for rerr == bufio.ErrBufferFull {
			line = nil
			_, rerr = r.ReadSlice('\n')
		}
		if len(line) == 0 && rerr != nil {
			break
		}
		if len(line) == 0 || len(line) >= 8192 || !bytes.Contains(line, worktreeStateNeedle) {
			continue
		}
		o := parseObj(line)
		if o == nil || o["type"] != "worktree-state" {
			continue
		}
		last = nil
		w, _ := o["worktreeSession"].(map[string]any)
		if w == nil {
			continue
		}
		sid, ok := w["sessionId"]
		if !ok {
			sid = o["sessionId"]
		}
		p, ok1 := w["worktreePath"].(string)
		b, ok2 := w["worktreeBranch"].(string)
		rr, ok3 := w["originalCwd"].(string)
		if sid == sessionID && ok1 && ok2 && ok3 {
			base, _ := w["originalHeadCommit"].(string)
			last = &SessionWorktree{Path: p, Branch: b, Repo: rr, BaseCommit: base}
		}
	}
	return last
}

// KeepReason says why the worktree must be kept although this session is being destroyed: another session
// works in it (several sessions can share a directory), or a different, still-running Claude holds its git
// lock. "" means it can go. pid 0 = unknown; isAlive nil means platform.IsAlive.
func (w SessionWorktree) KeepReason(sessionID string, pid int, rows []SessionRow, isAlive func(int) bool) string {
	if isAlive == nil {
		isAlive = platform.IsAlive
	}
	var others []string
	for _, r := range rows {
		if r.SessionID != sessionID && r.Cwd != "" && w.contains(r.Cwd) {
			others = append(others, r.Name)
		}
	}
	if len(others) > 0 {
		return "other sessions use it: " + strings.Join(others, ", ")
	}
	if lp := w.lockPid(); lp != 0 && lp != pid && isAlive(lp) {
		return fmt.Sprintf("it is locked by another running Claude (pid %d)", lp)
	}
	return ""
}

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	if a, err := filepath.Abs(p); err == nil {
		p = a
	}
	return filepath.Clean(p)
}

func (w SessionWorktree) contains(cwd string) bool {
	root, c := realPath(w.Path), realPath(cwd)
	return c == root || strings.HasPrefix(c, root+string(filepath.Separator))
}

var lockPidRE = regexp.MustCompile(`\(pid (\d+)`)

// lockPid is the pid in git's lock reason, e.g. "claude session probe (pid 78324 start …)"; 0 if none.
func (w SessionWorktree) lockPid() int {
	r, err := Git("-C", w.Path, "rev-parse", "--absolute-git-dir")
	if err != nil || r.Status != 0 {
		return 0
	}
	reason, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(r.Out)), "locked"))
	if err != nil {
		return 0
	}
	m := lockPidRE.FindSubmatch(reason)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(string(m[1]))
	return n
}

func (w SessionWorktree) Exists() bool { _, err := os.Stat(w.Path); return err == nil }

func gitLines(args ...string) []string {
	out := []string{}
	r, err := Git(args...)
	if err != nil || r.Status != 0 {
		return out
	}
	for _, l := range strings.Split(string(r.Out), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (w SessionWorktree) PendingWork() WorktreeWork {
	wk := WorktreeWork{Uncommitted: gitLines("-C", w.Path, "status", "--porcelain"), Commits: []string{}}
	if w.BaseCommit != "" {
		wk.Commits = gitLines("-C", w.Repo, "log", "--oneline", w.BaseCommit+".."+w.Branch)
	}
	return wk
}

// Remove removes the worktree (even locked or dirty: the caller has confirmed) and deletes its branch.
func (w SessionWorktree) Remove() error {
	if w.Exists() {
		r, err := Git("-C", w.Repo, "worktree", "remove", "--force", "--force", w.Path)
		if err != nil {
			return fmt.Errorf("git worktree remove: %w", err)
		}
		if r.Status != 0 {
			return fmt.Errorf("git worktree remove: %s", strings.TrimSpace(r.Err))
		}
	}
	_, _ = Git("-C", w.Repo, "worktree", "prune")
	_, _ = Git("-C", w.Repo, "branch", "-D", w.Branch) // may be gone already
	return nil
}
