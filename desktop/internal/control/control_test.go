package control

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	c, a, ok := Parse("rename abc  new name here")
	if !ok || c != "rename" || a != "abc  new name here" {
		t.Fatalf("%q %q %v", c, a, ok)
	}
	if c, a, ok = Parse("splitright"); !ok || c != "splitright" || a != "" {
		t.Fatal("no arg")
	}
	if _, _, ok = Parse("   "); ok {
		t.Fatal("blank")
	}
	if got := Lines([]byte("a 1\n\nb\r\n")); !reflect.DeepEqual(got, []string{"a 1", "b"}) {
		t.Fatalf("%q", got)
	}
}

func TestPollClaimsOnlyStableFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ctl")
	var ran []string
	c := &Channel{Path: p, Exec: func(l string) string { ran = append(ran, l); return "ok " + l }}
	if c.Poll() { // missing file
		t.Fatal("missing")
	}
	os.WriteFile(p, []byte("search foo\nstar x\n"), 0o644)
	if c.Poll() || len(ran) != 0 {
		t.Fatal("first tick only records the size")
	}
	// writer appends between ticks: size changed, still not claimed
	f, _ := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("state\n")
	f.Close()
	if c.Poll() || len(ran) != 0 {
		t.Fatal("growing file must not be claimed")
	}
	if !c.Poll() || len(ran) != 3 {
		t.Fatalf("stable file claimed: %v", ran)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("command file renamed away")
	}
	if _, err := os.Stat(p + ".claimed"); !os.IsNotExist(err) {
		t.Fatal("claimed file removed")
	}
	out, _ := os.ReadFile(p + ".out")
	if string(out) != "ok search foo\nok star x\nok state\n" {
		t.Fatalf("%q", out)
	}
	// a writer recreating the file after the claim is picked up next time
	os.WriteFile(p, []byte("quit\n"), 0o644)
	c.Poll()
	if !c.Poll() || !strings.HasSuffix(ran[len(ran)-1], "quit") {
		t.Fatal("second batch")
	}
}
