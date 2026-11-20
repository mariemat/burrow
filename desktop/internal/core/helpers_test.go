package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The Swift suite's fixtures are reused in place.
const fixturesDir = "../../../Tests/BurrowCoreTests/Fixtures"

func fixture(t testing.TB, name string) string {
	t.Helper()
	p := filepath.Join(fixturesDir, name)
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return p
}

func readFile(t testing.TB, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func writeFile(t testing.TB, p string, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustTime(t testing.TB, s string) time.Time {
	t.Helper()
	v, ok := ParseTime(s)
	if !ok {
		t.Fatalf("cannot parse %q", s)
	}
	return v
}

func rowsByID(rows []SessionRow) map[string]SessionRow {
	m := map[string]SessionRow{}
	for _, r := range rows {
		m[r.SessionID] = r
	}
	return m
}

func ids(rows []SessionRow) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.SessionID)
	}
	return out
}
