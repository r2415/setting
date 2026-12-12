package installer

import (
	"strings"

	"github.com/r2415/setting/internal/config"
)

func parentDir(p string) string {
	idx := strings.LastIndexAny(p, `/\`)
	if idx < 0 {
		return ""
	}
	if idx == 0 {
		return "/"
	}
	return p[:idx]
}

func isWindowsAppsStub(p string) bool {
	lower := strings.ToLower(strings.ReplaceAll(p, "/", `\`))
	return strings.Contains(lower, `\microsoft\windowsapps\`)
}

// Detect checks each selected tool's Detect entries and returns a map of toolID -> detected bin dir.
func Detect(
	m *config.Manifest,
	sel config.Selection,
	goos string,
	vars config.Vars,
	lookPath func(string) (string, error),
	isDir func(string) bool,
) map[string]string {
	toolByID := make(map[string]config.Tool, len(m.Tools))
	for _, t := range m.Tools {
		toolByID[t.ID] = t
	}

	detected := make(map[string]string)
	for _, id := range sel.Tools {
		t, ok := toolByID[id]
		if !ok {
			continue
		}
		for _, entry := range t.Detect {
			if strings.ContainsAny(entry, "/{") {
				expanded, err := config.Expand(entry, vars)
				if err != nil {
					continue
				}
				if isDir != nil && isDir(expanded) {
					detected[id] = expanded
					break
				}
				continue
			}
			if lookPath == nil {
				continue
			}
			p, err := lookPath(entry)
			if err != nil || p == "" {
				continue
			}
			if goos == "windows" && isWindowsAppsStub(p) {
				continue
			}
			if dir := parentDir(p); dir != "" {
				detected[id] = dir
				break
			}
		}
	}
	return detected
}
