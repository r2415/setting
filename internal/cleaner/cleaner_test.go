package cleaner

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/r2415/setting/internal/config"
	"github.com/r2415/setting/internal/installer"
	"github.com/r2415/setting/internal/state"
)

func TestCleanPlanNoState(t *testing.T) {
	target := installer.Target{
		GOOS: "windows",
		Vars: config.Vars{
			"HOME":         "C:/Users/u",
			"INSTALL_ROOT": "C:/Users/u/AppData/Local/labkit",
		},
	}
	actions := BuildCleanPlan(state.State{}, target)
	var all strings.Builder
	for _, a := range actions {
		all.WriteString(a.ID + "\n")
		for _, d := range a.Desc {
			all.WriteString("  " + d + "\n")
		}
	}
	txt := all.String()
	for _, want := range []string{
		`C:\Users\u\AppData\Local\labkit\tools`,
		`C:\Users\u\AppData\Local\labkit\tmp`,
		`git credential-cache exit`,
		`gh auth logout --hostname github.com`,
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("clean plan missing %q:\n%s", want, txt)
		}
	}
}

func TestCleanPlanOrdersCredsBeforeDirsAndPath(t *testing.T) {
	target := installer.Target{
		GOOS: "windows",
		Vars: config.Vars{
			"HOME":         "C:/Users/u",
			"INSTALL_ROOT": "C:/Users/u/AppData/Local/labkit",
		},
	}
	actions := BuildCleanPlan(state.State{}, target)
	byID := make(map[string]installer.Action, len(actions))
	for _, a := range actions {
		byID[a.ID] = a
	}
	for _, id := range []string{"clean:dirs", "clean:path"} {
		a := byID[id]
		hasGit := false
		hasGH := false
		for _, dep := range a.Needs {
			if dep == "clean:git-cred" {
				hasGit = true
			}
			if dep == "clean:gh-logout" {
				hasGH = true
			}
		}
		if !hasGit || !hasGH {
			t.Errorf("%s Needs = %v; must wait on clean:git-cred and clean:gh-logout", id, a.Needs)
		}
	}
}

func TestCleanPlanNeverTouchesCache(t *testing.T) {
	root := t.TempDir()
	cacheDir := filepath.Join(root, "cache")
	labkitExe := filepath.Join(root, "labkit", "bin", "labkit.exe")
	target := installer.Target{
		GOOS:     "windows",
		CacheDir: filepath.ToSlash(cacheDir),
		Vars: config.Vars{
			"HOME":         filepath.ToSlash(root),
			"INSTALL_ROOT": filepath.ToSlash(filepath.Join(root, "labkit")),
			"LABKIT_EXE":   filepath.ToSlash(labkitExe),
		},
	}
	st := state.State{
		PlacedFiles: []string{filepath.Join(root, "work", ".env")},
		MCPIDs:      []string{"github"},
		PathEntries: []string{filepath.Join(root, "work", ".venv", "Scripts")},
	}
	actions := BuildCleanPlan(st, target)
	for _, a := range actions {
		for _, d := range a.Desc {
			if strings.Contains(d, filepath.Base(cacheDir)) && strings.Contains(strings.ToLower(d), "remove") {
				t.Fatalf("clean plan must never touch cache dir: %s", d)
			}
			if strings.Contains(d, "labkit.exe") {
				t.Fatalf("clean plan must never delete labkit binary: %s", d)
			}
		}
	}
}
