package config

import (
	"fmt"
	"regexp"
	"strings"
)

// Vars maps placeholder names (such as HOME or BIN:node) to expanded path values.
type Vars map[string]string

var placeholderRe = regexp.MustCompile(`\{([^{}]+)\}`)

// Expand replaces all {KEY} placeholders in s using v, returning an error on unknown keys.
func Expand(s string, v Vars) (string, error) {
	if !strings.Contains(s, "{") {
		return s, nil
	}
	var missing string
	out := placeholderRe.ReplaceAllStringFunc(s, func(tok string) string {
		if missing != "" {
			return tok
		}
		key := tok[1 : len(tok)-1]
		val, ok := v[key]
		if !ok {
			missing = key
			return tok
		}
		return val
	})
	if missing != "" {
		return "", fmt.Errorf("unknown placeholder {%s} in %q", missing, s)
	}
	return out, nil
}

func normSlash(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	return p
}

// DefaultVars constructs baseline path placeholder values for goos from getenv and m.Settings.
func DefaultVars(goos string, getenv func(string) string, m *Manifest, labkitExe string) Vars {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	v := make(Vars)

	var home string
	if goos == "windows" {
		home = normSlash(getenv("USERPROFILE"))
	}
	if home == "" {
		home = normSlash(getenv("HOME"))
	}
	v["HOME"] = home

	if goos == "windows" {
		v["EXE"] = ".exe"
		localApp := normSlash(getenv("LOCALAPPDATA"))
		if localApp == "" && home != "" {
			localApp = home + "/AppData/Local"
		}
		v["LOCALAPPDATA"] = localApp

		appData := normSlash(getenv("APPDATA"))
		if appData == "" && home != "" {
			appData = home + "/AppData/Roaming"
		}
		v["VSCODE_USER"] = appData + "/Code/User"
	} else {
		v["EXE"] = ""
		v["LOCALAPPDATA"] = home + "/.local/share"
		v["VSCODE_USER"] = home + "/.config/Code/User"
	}

	installRoot := ""
	if m != nil && m.Settings.InstallRoot != "" {
		if expanded, err := Expand(normSlash(m.Settings.InstallRoot), v); err == nil {
			installRoot = expanded
		}
	}
	if installRoot == "" {
		if goos == "windows" {
			installRoot = v["LOCALAPPDATA"] + "/labkit"
		} else {
			installRoot = home + "/.local/share/labkit"
		}
	}
	v["INSTALL_ROOT"] = normSlash(installRoot)

	workspace := ""
	if m != nil && m.Settings.Workspace != "" {
		if expanded, err := Expand(normSlash(m.Settings.Workspace), v); err == nil {
			workspace = expanded
		}
	}
	if workspace == "" {
		workspace = home + "/work"
	}
	v["WORKSPACE"] = normSlash(workspace)

	venv := ""
	if m != nil && m.Settings.Venv != "" {
		if expanded, err := Expand(normSlash(m.Settings.Venv), v); err == nil {
			venv = expanded
		}
	}
	if venv == "" {
		venv = v["WORKSPACE"] + "/.venv"
	}
	v["VENV"] = normSlash(venv)

	if labkitExe != "" {
		v["LABKIT_EXE"] = normSlash(labkitExe)
	} else {
		v["LABKIT_EXE"] = v["INSTALL_ROOT"] + "/bin/labkit" + v["EXE"]
	}

	return v
}
