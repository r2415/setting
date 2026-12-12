package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadEmbedded(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "valid.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := Load("", b, nil)
	if err != nil {
		t.Fatalf("Load embedded failed: %v", err)
	}
	if len(m.Presets) != 2 {
		t.Fatalf("Presets = %d, want 2", len(m.Presets))
	}
}

func TestLoadPath(t *testing.T) {
	p := filepath.Join("testdata", "valid.yaml")
	m, err := Load(p, nil, nil)
	if err != nil {
		t.Fatalf("Load path failed: %v", err)
	}
	if m.Settings.Git.Name != "r2415" {
		t.Fatalf("Git.Name = %q, want r2415", m.Settings.Git.Name)
	}
}

func TestLoadURL(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "valid.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	called := ""
	m, err := Load("https://example.com/manifest.yaml", nil, func(u string) ([]byte, error) {
		called = u
		return b, nil
	})
	if err != nil {
		t.Fatalf("Load URL failed: %v", err)
	}
	if called != "https://example.com/manifest.yaml" {
		t.Fatalf("fetch called with %q", called)
	}
	if m.Version != 1 {
		t.Fatalf("Version = %d, want 1", m.Version)
	}

	_, err = Load("https://example.com/fail.yaml", nil, func(string) ([]byte, error) {
		return nil, errors.New("boom")
	})
	if err == nil {
		t.Fatal("expected error when fetch fails")
	}
}

func TestExpand(t *testing.T) {
	v := Vars{
		"HOME":     "C:/Users/u",
		"BIN:node": "C:/Users/u/AppData/Local/labkit/tools/node",
	}
	got, err := Expand("{HOME}/work and {BIN:node}/npx", v)
	if err != nil {
		t.Fatalf("Expand failed: %v", err)
	}
	want := "C:/Users/u/work and C:/Users/u/AppData/Local/labkit/tools/node/npx"
	if got != want {
		t.Fatalf("Expand = %q, want %q", got, want)
	}

	_, err = Expand("{NOPE}/x", v)
	if err == nil || !strings.Contains(err.Error(), "NOPE") {
		t.Fatalf("expected error for unknown placeholder, got: %v", err)
	}
}

func TestDefaultVarsFallbacks(t *testing.T) {
	m := &Manifest{}
	env := map[string]string{
		"USERPROFILE": `C:\Users\교육생-PC10`,
	}
	v := DefaultVars("windows", func(k string) string { return env[k] }, m, "")
	if v["HOME"] != "C:/Users/교육생-PC10" {
		t.Errorf("HOME = %q", v["HOME"])
	}
	if v["LOCALAPPDATA"] != "C:/Users/교육생-PC10/AppData/Local" {
		t.Errorf("LOCALAPPDATA = %q", v["LOCALAPPDATA"])
	}
	if v["INSTALL_ROOT"] != "C:/Users/교육생-PC10/AppData/Local/labkit" {
		t.Errorf("INSTALL_ROOT = %q", v["INSTALL_ROOT"])
	}
	if v["VENV"] != "C:/Users/교육생-PC10/work/.venv" {
		t.Errorf("VENV = %q", v["VENV"])
	}
	if v["VSCODE_USER"] != "C:/Users/교육생-PC10/AppData/Roaming/Code/User" {
		t.Errorf("VSCODE_USER = %q", v["VSCODE_USER"])
	}
	if v["LABKIT_EXE"] != "C:/Users/교육생-PC10/AppData/Local/labkit/bin/labkit.exe" {
		t.Errorf("LABKIT_EXE = %q", v["LABKIT_EXE"])
	}
	if v["EXE"] != ".exe" {
		t.Errorf("EXE = %q", v["EXE"])
	}
}

func TestDefaultsUnion(t *testing.T) {
	m := loadTestManifest(t)
	// Add shared non-always tool to both presets to verify dedupe & manifest order
	m.Presets[0].Select.Tools = append(m.Presets[0].Select.Tools, "ripgrep")
	m.Presets[1].Select.Tools = append(m.Presets[1].Select.Tools, "uv", "ripgrep")

	got := m.Defaults([]string{"web", "ai"})
	wantTools := []string{"uv", "ripgrep"} // manifest order, deduped, excludes always "git"
	if !reflect.DeepEqual(got.Tools, wantTools) {
		t.Errorf("Defaults.Tools = %v, want %v", got.Tools, wantTools)
	}
	wantExt := []string{"ms-toolsai.jupyter", "bradlc.vscode-tailwindcss"} // excludes always "ms-python.python"
	if !reflect.DeepEqual(got.Extensions, wantExt) {
		t.Errorf("Defaults.Extensions = %v, want %v", got.Extensions, wantExt)
	}
	// context7 is always:true so excluded from Defaults; playwright stays
	wantMCP := []string{"playwright"}
	if !reflect.DeepEqual(got.MCP, wantMCP) {
		t.Errorf("Defaults.MCP = %v, want %v", got.MCP, wantMCP)
	}
}

func TestResolveAddsAlways(t *testing.T) {
	m := loadTestManifest(t)
	sel := Selection{
		Extensions: []string{"bradlc.vscode-tailwindcss"},
		Tools:      []string{"ripgrep"},
		MCP:        []string{"playwright"},
	}
	got := m.Resolve(sel)
	if !reflect.DeepEqual(got.Tools, []string{"git", "ripgrep"}) {
		t.Errorf("Resolve.Tools = %v", got.Tools)
	}
	if !reflect.DeepEqual(got.Extensions, []string{"ms-python.python", "bradlc.vscode-tailwindcss"}) {
		t.Errorf("Resolve.Extensions = %v", got.Extensions)
	}
	if !reflect.DeepEqual(got.Dotfiles, []string{"vscode-settings"}) {
		t.Errorf("Resolve.Dotfiles = %v", got.Dotfiles)
	}
	if !reflect.DeepEqual(got.MCP, []string{"context7", "playwright"}) {
		t.Errorf("Resolve.MCP = %v", got.MCP)
	}
}
