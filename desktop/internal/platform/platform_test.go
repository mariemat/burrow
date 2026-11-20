package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestQuote(t *testing.T) {
	cases := []struct{ in, posix, ps string }{
		{"claude", "claude", "claude"},
		{"--resume", "--resume", "--resume"},
		{"", "''", "''"},
		{"a b", "'a b'", "'a b'"},
		{"it's", `'it'\''s'`, "'it''s'"},
		{`C:\Program Files\x`, `'C:\Program Files\x'`, `'C:\Program Files\x'`},
		{"$HOME", "'$HOME'", "'$HOME'"},
	}
	for _, c := range cases {
		if got := QuotePOSIX(c.in); got != c.posix {
			t.Errorf("QuotePOSIX(%q)=%q want %q", c.in, got, c.posix)
		}
		if got := QuotePowerShell(c.in); got != c.ps {
			t.Errorf("QuotePowerShell(%q)=%q want %q", c.in, got, c.ps)
		}
	}
}

func TestDirsAreAbsoluteAndNamed(t *testing.T) {
	if d := AppDataDir(); filepath.Base(d) != "burrow" {
		t.Errorf("AppDataDir=%q", d)
	}
	if d := ClaudeDir(); filepath.Base(d) != ".claude" {
		t.Errorf("ClaudeDir=%q", d)
	}
}

func TestLinuxXDG(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux only")
	}
	x := t.TempDir()
	t.Setenv("XDG_STATE_HOME", x)
	if got, want := AppDataDir(), filepath.Join(x, "burrow"); got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestProcessLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	if IsAlive(0) || IsAlive(-3) {
		t.Fatal("invalid pids must not be alive")
	}
	if !IsAlive(os.Getpid()) {
		t.Fatal("self must be alive")
	}
	cmd := exec.Command("sleep", "60") // spawned by this test, so safe to kill
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	if !IsAlive(cmd.Process.Pid) {
		t.Fatal("child should be alive")
	}
	if err := Terminate(cmd.Process.Pid, false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("child survived SIGTERM")
	}
	if err := Terminate(1, true); err != ErrNoProcess {
		t.Errorf("pid 1 must be refused, got %v", err)
	}
}
