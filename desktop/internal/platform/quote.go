package platform

import "strings"

// QuotePOSIX quotes one argument for sh/bash/zsh. Plain tokens are returned unchanged.
func QuotePOSIX(s string) string {
	if s != "" && !strings.ContainsFunc(s, func(r rune) bool { return !isSafe(r) }) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// QuotePowerShell quotes one argument for PowerShell (single-quoted literal, '' escapes).
func QuotePowerShell(s string) string {
	if s != "" && !strings.ContainsFunc(s, func(r rune) bool { return !isSafe(r) }) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func isSafe(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	return strings.ContainsRune("-_./:=@%+,", r)
}

func joinQuoted(q func(string) string, args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = q(a)
	}
	return strings.Join(out, " ")
}
