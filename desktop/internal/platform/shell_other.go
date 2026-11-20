//go:build !windows

package platform

// ShellQuote quotes one argument for the platform's launch shell (POSIX sh).
func ShellQuote(s string) string { return QuotePOSIX(s) }

// LaunchLine builds the command line typed into a new terminal: cd to cwd, then run exe.
func LaunchLine(cwd, exe string, args []string) string {
	line := ShellQuote(exe)
	if len(args) > 0 {
		line += " " + joinQuoted(ShellQuote, args)
	}
	if cwd == "" {
		return line
	}
	return "cd " + ShellQuote(cwd) + " && " + line
}
