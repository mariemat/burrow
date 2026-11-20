// Package control is the test/automation file channel (port of Control.swift), enabled only when
// BURROW_CONTROL_FILE is set. The file is polled; once its size has held for a whole tick (the writer is
// done) it is claimed by atomic rename, one command per line is executed, and results are appended
// to "<file>.out".
package control

import (
	"context"
	"os"
	"strings"
	"time"
)

// Parse splits a line into command and argument (split on the first space, like Swift's maxSplits: 1).
// Blank lines yield ok=false.
func Parse(line string) (cmd, arg string, ok bool) {
	line = strings.TrimRight(line, "\r")
	if strings.TrimSpace(line) == "" {
		return "", "", false
	}
	cmd, arg, _ = strings.Cut(line, " ")
	return cmd, arg, true
}

// Lines splits file content into command lines, dropping empty ones.
func Lines(data []byte) []string {
	out := []string{}
	for _, l := range strings.Split(string(data), "\n") {
		if _, _, ok := Parse(l); ok {
			out = append(out, strings.TrimRight(l, "\r"))
		}
	}
	return out
}

// Channel polls Path. Exec runs one command line and returns the text to append to the .out file.
type Channel struct {
	Path     string
	Exec     func(line string) string
	Interval time.Duration

	lastSize int64
}

func (c *Channel) out(s string) {
	f, err := os.OpenFile(c.Path+".out", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(s + "\n")
}

// Poll performs one tick; it reports whether a command file was claimed and executed.
func (c *Channel) Poll() bool {
	st, err := os.Stat(c.Path)
	var size int64
	if err == nil {
		size = st.Size()
	}
	if size <= 0 || size != c.lastSize {
		c.lastSize = size
		return false
	}
	c.lastSize = 0
	claimed := c.Path + ".claimed"
	if os.Rename(c.Path, claimed) != nil {
		return false
	}
	data, err := os.ReadFile(claimed)
	_ = os.Remove(claimed)
	if err != nil {
		return false
	}
	for _, l := range Lines(data) {
		c.out(c.Exec(l))
	}
	return true
}

// Run creates the (empty) command file and polls until ctx is done.
func (c *Channel) Run(ctx context.Context) {
	if c.Interval <= 0 {
		c.Interval = 250 * time.Millisecond
	}
	_ = os.WriteFile(c.Path, nil, 0o644)
	t := time.NewTicker(c.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.Poll()
		}
	}
}
