package installer

import (
	"strings"
	"unicode"
)

const specialShellChars = `'"$;&|<>()` + "`" + `*?[]{}#`

func needsQuotes(arg string) bool {
	if arg == "" {
		return true
	}
	for _, r := range arg {
		if unicode.IsSpace(r) || strings.ContainsRune(specialShellChars, r) {
			return true
		}
	}
	return false
}

func quoteArg(goos, arg string) string {
	if !needsQuotes(arg) {
		return arg
	}
	if goos == "windows" {
		return "'" + strings.ReplaceAll(arg, "'", "''") + "'"
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

// FormatCommand renders name and args as a copy-pastable shell command line for goos.
func FormatCommand(goos, name string, args ...string) string {
	parts := make([]string, 0, 1+len(args))
	parts = append(parts, quoteArg(goos, name))
	for _, a := range args {
		parts = append(parts, quoteArg(goos, a))
	}
	return strings.Join(parts, " ")
}
