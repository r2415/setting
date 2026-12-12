package installer

import (
	"os"
	"strings"
)

func normalizePathEntry(p, sep string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	if sep == ";" {
		if len(trimmed) == 3 && ((trimmed[0] >= 'A' && trimmed[0] <= 'Z') || (trimmed[0] >= 'a' && trimmed[0] <= 'z')) && trimmed[1] == ':' && trimmed[2] == '\\' {
			return trimmed
		}
		return strings.TrimRight(trimmed, `\/`)
	}
	if trimmed == "/" {
		return "/"
	}
	return strings.TrimRight(trimmed, "/")
}

func pathEqual(a, b, sep string) bool {
	if sep == ";" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func isWindowsApps(entry string) bool {
	return strings.Contains(strings.ToLower(entry), `\microsoft\windowsapps`)
}

// UpdatePathString inserts or prepends target into pathStr (deduplicating entries and placing
// prepended Windows paths ahead of WindowsApps stubs). Returns ("", false) if unchanged.
func UpdatePathString(pathStr, target string, prepend bool, sep string) (string, bool) {
	return updatePathStringWithExpand(pathStr, target, prepend, sep, nil)
}

func updatePathStringWithExpand(pathStr, target string, prepend bool, sep string, expand func(string) string) (string, bool) {
	if sep == "" {
		sep = string(os.PathListSeparator)
	}
	targetNorm := normalizePathEntry(target, sep)
	if targetNorm == "" {
		return "", false
	}

	normExpanded := func(s string) string {
		if expand != nil {
			if e := normalizePathEntry(expand(s), sep); e != "" {
				return e
			}
		}
		return s
	}

	targetExp := normExpanded(targetNorm)

	var list []string
	seen := make(map[string]bool)
	keyOf := func(s string) string {
		e := normExpanded(s)
		if sep == ";" {
			return strings.ToLower(e)
		}
		return e
	}

	for _, raw := range strings.Split(pathStr, sep) {
		norm := normalizePathEntry(raw, sep)
		if norm == "" {
			continue
		}
		k := keyOf(norm)
		if !seen[k] {
			seen[k] = true
			list = append(list, norm)
		}
	}

	existingIdx := -1
	winAppsIdx := -1
	for i, item := range list {
		if existingIdx < 0 && pathEqual(normExpanded(item), targetExp, sep) {
			existingIdx = i
		}
		if winAppsIdx < 0 && sep == ";" && isWindowsApps(item) {
			winAppsIdx = i
		}
	}

	if existingIdx < 0 {
		if prepend {
			list = append([]string{targetNorm}, list...)
		} else {
			list = append(list, targetNorm)
		}
	} else if prepend && winAppsIdx >= 0 && existingIdx > winAppsIdx {
		val := list[existingIdx]
		list = append(list[:existingIdx], list[existingIdx+1:]...)
		list = append(list[:winAppsIdx], append([]string{val}, list[winAppsIdx:]...)...)
	}

	joined := strings.Join(list, sep)
	if joined == pathStr {
		return "", false
	}
	return joined, true
}

// RemovePathUnder removes any PATH entries equal to or nested under root.
func RemovePathUnder(pathStr, root, sep string) string {
	if sep == "" {
		sep = string(os.PathListSeparator)
	}
	rootNorm := normalizePathEntry(root, sep)
	if rootNorm == "" {
		return pathStr
	}

	slash := "/"
	if sep == ";" {
		slash = `\`
	}
	prefix := rootNorm
	if !strings.HasSuffix(prefix, slash) {
		prefix += slash
	}

	var kept []string
	for _, raw := range strings.Split(pathStr, sep) {
		norm := normalizePathEntry(raw, sep)
		if norm == "" {
			continue
		}
		if sep == ";" {
			lowerNorm := strings.ToLower(norm)
			if lowerNorm == strings.ToLower(rootNorm) || strings.HasPrefix(lowerNorm, strings.ToLower(prefix)) {
				continue
			}
		} else {
			if norm == rootNorm || strings.HasPrefix(norm, prefix) {
				continue
			}
		}
		kept = append(kept, norm)
	}
	return strings.Join(kept, sep)
}
