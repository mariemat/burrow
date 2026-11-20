// burrow-hook is registered in Claude's settings.json; Claude pipes each hook event as JSON on stdin and
// this appends a compact record to <appdata>/events.jsonl. It never fails and never prints.
package main

import (
	"io"
	"os"

	"burrow/desktop/internal/core"
)

func run(stdin io.Reader, p core.Paths, ppid int) {
	core.RunHook(stdin, p, ppid)
}

func main() {
	// Only the state dir matters here; DefaultPaths honours BURROW_STATE_DIR and has no side effects.
	run(os.Stdin, core.DefaultPaths(), os.Getppid())
	os.Exit(0)
}
