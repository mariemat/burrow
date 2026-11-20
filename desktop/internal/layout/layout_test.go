package layout

import (
	"fmt"
	"testing"
)

func counter() func(Kind) string {
	n := 0
	return func(Kind) string { n++; return fmt.Sprintf("p%d", n) }
}

func TestSplitFocusRemove(t *testing.T) {
	l := New("s", "/w")
	l.SetupSingle("c")
	if l.Split(true, "a") == nil || l.Focused != "a" {
		t.Fatal("split right focuses new shell")
	}
	// focus left/right
	if id, ok := l.MoveFocus(Left); !ok || id != "c" {
		t.Fatalf("left: %v %v", id, ok)
	}
	if _, ok := l.MoveFocus(Left); ok {
		t.Fatal("no pane further left")
	}
	if id, _ := l.MoveFocus(Right); id != "a" {
		t.Fatal("right")
	}
	// split down the shell: a over b
	l.Split(false, "b")
	if id, _ := l.MoveFocus(Up); id != "a" {
		t.Fatalf("up got %s", id)
	}
	if id, _ := l.MoveFocus(Down); id != "b" {
		t.Fatalf("down got %s", id)
	}
	if id, _ := l.MoveFocus(Left); id != "c" {
		t.Fatalf("left from b got %s", id)
	}
	if l.ShellCount() != 2 {
		t.Fatal("shells")
	}
	// claude pane is not closable as shell
	if _, ok := l.CloseFocusedShell(); ok {
		t.Fatal("claude must not close via closeshell")
	}
	l.Focus("b")
	if id, ok := l.CloseFocusedShell(); !ok || id != "b" || l.Focused != "a" {
		t.Fatalf("close b: %v %v focus=%s", id, ok, l.Focused)
	}
	if l.RemovePane("a") || l.RemovePane("zz") {
		t.Fatal("not empty")
	}
	if !l.RemovePane("c") || l.Root != nil {
		t.Fatal("empty after last pane")
	}
}

func TestShellSplitCwd(t *testing.T) {
	l := New("s", "/w")
	l.SetupSingle("c")
	if p := l.Split(true, "a"); p.Cwd != "/w" {
		t.Fatal(p.Cwd)
	}
	l.Panes["a"].Cwd = "/other"
	if p := l.Split(false, "b"); p.Cwd != "/other" {
		t.Fatal(p.Cwd)
	}
}

func TestSerializeRestoreRoundTrip(t *testing.T) {
	l := New("s", "/w")
	l.SetupSingle("c")
	l.Split(true, "a")
	l.Split(false, "b")
	l.SetRatio(l.Root.ID, 0.7)
	sv := l.Serialize()
	data, _ := MarshalSaved(map[string]*Saved{"s": sv})
	m, err := UnmarshalSaved(data)
	if err != nil {
		t.Fatal(err)
	}
	r := New("s", "/w")
	var kinds []Kind
	id := counter()
	r.Restore(m["s"], func(k Kind) string { kinds = append(kinds, k); return id(k) }, func(string) bool { return true })
	if len(r.Panes) != 3 || r.ShellCount() != 2 || r.Root.Ratio != 0.7 || !r.Root.SideBySide {
		t.Fatalf("restored %+v", r.Root)
	}
	if r.Focused != r.ClaudePane().ID {
		t.Fatal("claude focused")
	}
	if r.Root.Second.SideBySide {
		t.Fatal("nested split is down")
	}
}

func TestRestoreMissingDirAndMissingClaude(t *testing.T) {
	sv := &Saved{Leaf: true, Kind: Shell, Cwd: "/gone"}
	r := New("s", "/w")
	r.Restore(sv, counter(), func(string) bool { return false })
	if len(r.Panes) != 2 || r.ClaudePane() == nil {
		t.Fatal("claude re-added")
	}
	if r.Root.Ratio != 0.6 || r.Root.First.Pane != r.ClaudePane().ID {
		t.Fatal("claude on the left at 0.6")
	}
	for _, p := range r.Panes {
		if p.Kind == Shell && p.Cwd != "/w" {
			t.Fatal("missing dir falls back to session cwd")
		}
	}
}

func TestGeometryAndRatioClamp(t *testing.T) {
	l := New("s", "/w")
	l.SetupSingle("c")
	l.Split(true, "a")
	if !l.SetRatio(l.Root.ID, 0.99) || l.Root.Ratio != 0.9 {
		t.Fatal("clamp")
	}
	if l.SetRatio(999, 0.5) {
		t.Fatal("unknown node")
	}
	panes, divs := l.Geometry()
	if len(panes) != 2 || len(divs) != 1 || panes[1].X < 0.89 {
		t.Fatalf("%+v %+v", panes, divs)
	}
}
