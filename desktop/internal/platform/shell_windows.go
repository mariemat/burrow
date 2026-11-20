package platform

// ShellQuote quotes one argument for PowerShell.
func ShellQuote(s string) string { return QuotePowerShell(s) }

// LaunchLine builds the command line typed into a new PowerShell: Set-Location, then run exe.
func LaunchLine(cwd, exe string, args []string) string {
	line := ShellQuote(exe)
	if len(args) > 0 {
		line += " " + joinQuoted(ShellQuote, args)
	}
	if cwd == "" {
		return line
	}
	return "Set-Location -LiteralPath " + ShellQuote(cwd) + "; " + line
}
