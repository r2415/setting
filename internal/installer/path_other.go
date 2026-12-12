//go:build !windows

package installer

import "os"

// SetUserPath updates the current process PATH on non-Windows platforms.
func SetUserPath(dirs []string) error {
	curProc := os.Getenv("PATH")
	for i := len(dirs) - 1; i >= 0; i-- {
		if next, ok := UpdatePathString(curProc, dirs[i], true, ":"); ok {
			curProc = next
		}
	}
	return os.Setenv("PATH", curProc)
}

// RemoveUserPath strips entries under root and any explicit extra paths from the process PATH.
func RemoveUserPath(root string, extra []string) error {
	out := RemovePathUnder(os.Getenv("PATH"), root, ":")
	for _, ex := range extra {
		if ex != "" {
			out = RemovePathUnder(out, ex, ":")
		}
	}
	return os.Setenv("PATH", out)
}
