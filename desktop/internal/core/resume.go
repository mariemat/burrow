package core

import (
	"context"
	"errors"
	"os"
	"time"

	"burrow/desktop/internal/platform"
)

// ResumeCommand is what burrow runs in a new terminal.
type ResumeCommand struct {
	Executable string   `json:"executable"`
	Arguments  []string `json:"arguments"`
	Cwd        string   `json:"cwd"`
}

// ShellLine is the quoted command (no cd), e.g. `claude --resume <id>`.
func (c ResumeCommand) ShellLine() string {
	line := platform.ShellQuote(c.Executable)
	for _, a := range c.Arguments {
		line += " " + platform.ShellQuote(a)
	}
	return line
}

// LaunchLine is what to type into a fresh shell on this OS: change dir, then run (POSIX or PowerShell).
func (c ResumeCommand) LaunchLine() string {
	return platform.LaunchLine(c.Cwd, c.Executable, c.Arguments)
}

func newResume(sessionID, cwd string) ResumeCommand {
	return ResumeCommand{Executable: "claude", Arguments: []string{"--resume", sessionID}, Cwd: cwd}
}

// ImportPlan is the plan to take over a session that is live in another terminal.
type ImportPlan struct {
	SessionID       string        `json:"sessionId"`
	Name            string        `json:"name"`
	Pid             int           `json:"pid"`
	Cwd             string        `json:"cwd"`
	SigtermTimeout  float64       `json:"sigtermTimeoutSeconds"`
	Resume          ResumeCommand `json:"resume"`
	Risky           bool          `json:"risky"` // mid-turn: killing may leave partial edits
	CwdExists       bool          `json:"cwdExists"`
	ConfirmationTxt string        `json:"confirmationText"`
}

func DirExists(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

// PlanImport returns nil unless the row is live with a pid. sigtermTimeout <= 0 means 5s; dirExists nil means DirExists.
func PlanImport(row SessionRow, sigtermTimeout float64, dirExists func(string) bool) *ImportPlan {
	if !row.IsLive || row.Pid == 0 {
		return nil
	}
	if sigtermTimeout <= 0 {
		sigtermTimeout = 5
	}
	if dirExists == nil {
		dirExists = DirExists
	}
	cwd := row.Cwd
	if cwd == "" {
		cwd, _ = os.UserHomeDir()
	}
	risky := row.State == StateWorking || row.State == StateNeedsApproval
	txt := "burrow will close this session in its current terminal and reopen it here. Unsent input there will be lost."
	if risky {
		txt += " WARNING: this session is working; terminating it mid-tool-call may leave partial edits."
	}
	return &ImportPlan{SessionID: row.SessionID, Name: row.Name, Pid: row.Pid, Cwd: cwd, SigtermTimeout: sigtermTimeout,
		Resume: newResume(row.SessionID, cwd), Risky: risky, CwdExists: dirExists(cwd), ConfirmationTxt: txt}
}

// PastPlan is the plan to resume a session that is not live.
type PastPlan struct {
	Kind      string         `json:"kind"` // "ready" | "cwdMissing"
	Resume    *ResumeCommand `json:"resume,omitempty"`
	SessionID string         `json:"sessionId,omitempty"`
	Cwd       string         `json:"cwd,omitempty"` // for cwdMissing: the missing dir ("" if unknown); UI offers another
}

func PlanPast(row SessionRow, dirExists func(string) bool) PastPlan {
	if dirExists == nil {
		dirExists = DirExists
	}
	if row.Cwd == "" || !dirExists(row.Cwd) {
		return PastPlan{Kind: "cwdMissing", SessionID: row.SessionID, Cwd: row.Cwd}
	}
	r := newResume(row.SessionID, row.Cwd)
	return PastPlan{Kind: "ready", Resume: &r}
}

// ResumeIn resumes in a user-chosen directory (after cwdMissing).
func ResumeIn(sessionID, cwd string) ResumeCommand { return newResume(sessionID, cwd) }

type TerminationOutcome string

const (
	OutcomeAlreadyGone TerminationOutcome = "alreadyGone"
	OutcomeExited      TerminationOutcome = "exited"
	OutcomeKilled      TerminationOutcome = "killed"
	OutcomeFailed      TerminationOutcome = "failed"
)

// TerminateOptions: zero values mean Timeout 5s, KillWait 2s, PollInterval 50ms, platform probes.
type TerminateOptions struct {
	Timeout      time.Duration
	KillWait     time.Duration
	PollInterval time.Duration
	IsAlive      func(pid int) bool
	Terminate    func(pid int, force bool) error
}

// TerminateAndWait does SIGTERM, polls until gone or timeout, then SIGKILL (and waits up to KillWait).
// On Windows both steps are TerminateProcess. pid <= 1 is refused as alreadyGone.
func TerminateAndWait(ctx context.Context, pid int, o TerminateOptions) (TerminationOutcome, error) {
	if o.Timeout <= 0 {
		o.Timeout = 5 * time.Second
	}
	if o.KillWait <= 0 {
		o.KillWait = 2 * time.Second
	}
	if o.PollInterval <= 0 {
		o.PollInterval = 50 * time.Millisecond
	}
	if o.IsAlive == nil {
		o.IsAlive = platform.IsAlive
	}
	if o.Terminate == nil {
		o.Terminate = platform.Terminate
	}
	if pid <= 1 || !o.IsAlive(pid) {
		return OutcomeAlreadyGone, nil
	}
	if err := o.Terminate(pid, false); err != nil {
		if errors.Is(err, platform.ErrNoProcess) {
			return OutcomeAlreadyGone, nil
		}
		return OutcomeFailed, err
	}
	if waitGone(ctx, pid, o.Timeout, o.PollInterval, o.IsAlive) {
		return OutcomeExited, nil
	}
	if err := o.Terminate(pid, true); err != nil && !errors.Is(err, platform.ErrNoProcess) {
		return OutcomeFailed, err
	}
	if waitGone(ctx, pid, o.KillWait, o.PollInterval, o.IsAlive) {
		return OutcomeKilled, nil
	}
	if err := ctx.Err(); err != nil {
		return OutcomeFailed, err
	}
	return OutcomeFailed, errors.New("process still alive after kill")
}

func waitGone(ctx context.Context, pid int, d, poll time.Duration, isAlive func(int) bool) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if !isAlive(pid) {
			return true
		}
		select {
		case <-ctx.Done():
			return !isAlive(pid)
		case <-time.After(poll):
		}
	}
	return !isAlive(pid)
}
