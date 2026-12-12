package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r2415/setting"
	"github.com/r2415/setting/internal/config"
	"github.com/r2415/setting/internal/installer"
	"github.com/r2415/setting/internal/state"
	"github.com/r2415/setting/internal/tui"
)

func TestEmbeddedManifestValidBothOS(t *testing.T) {
	m, err := config.Parse(setting.DefaultManifest)
	if err != nil {
		t.Fatalf("Parse DefaultManifest failed: %v", err)
	}
	if err := m.Validate("windows"); err != nil {
		t.Errorf("Validate(windows) failed: %v", err)
	}
	if err := m.Validate("linux"); err != nil {
		t.Errorf("Validate(linux) failed: %v", err)
	}
}

type failFetcher struct{}

func (failFetcher) Fetch(context.Context, string, string) error {
	return os.ErrInvalid
}

func TestDryRunWritesNothing(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	localApp := filepath.Join(tmp, "local")
	appData := filepath.Join(tmp, "roaming")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(localApp, 0o755); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	fetchCalled := false
	deps := Deps{
		GOOS:   "windows",
		Stdout: &out,
		Stderr: &out,
		Getenv: func(k string) string {
			switch k {
			case "USERPROFILE", "HOME":
				return home
			case "LOCALAPPDATA":
				return localApp
			case "APPDATA":
				return appData
			}
			return ""
		},
		Fetcher: &countingFetcher{onCall: func() { fetchCalled = true }},
		Runner:  &noopRunner{},
		SelectPresets: func(*config.Manifest) ([]string, error) {
			return []string{"ai"}, nil
		},
		SelectItems: func(m *config.Manifest, groups []tui.Group) (config.Selection, error) {
			return m.Defaults([]string{"ai"}), nil
		},
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
		IsDir:    func(string) bool { return false },
	}

	code := run(context.Background(), []string{"--dry-run"}, deps)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\noutput:\n%s", code, out.String())
	}
	if fetchCalled {
		t.Fatalf("Fetcher should never be called in --dry-run")
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Fatalf("home dir modified during --dry-run: %v", entries)
	}
	if entries, _ := os.ReadDir(localApp); len(entries) != 0 {
		t.Fatalf("localApp dir modified during --dry-run: %v", entries)
	}
	if !strings.Contains(out.String(), "uv venv --python 3.13") {
		t.Fatalf("stdout missing 'uv venv --python 3.13':\n%s", out.String())
	}
}

func TestCancelExits130(t *testing.T) {
	tmp := t.TempDir()
	var out bytes.Buffer
	deps := Deps{
		GOOS:   "windows",
		Stdout: &out,
		Stderr: &out,
		Getenv: func(k string) string {
			if k == "USERPROFILE" || k == "HOME" || k == "LOCALAPPDATA" {
				return tmp
			}
			return ""
		},
		SelectPresets: func(*config.Manifest) ([]string, error) {
			return nil, tui.ErrCancelled
		},
	}
	if code := run(context.Background(), nil, deps); code != 130 {
		t.Fatalf("exit code = %d, want 130", code)
	}
}

func TestCleanDryRunNoState(t *testing.T) {
	tmp := t.TempDir()
	var out bytes.Buffer
	deps := Deps{
		GOOS:   "windows",
		Stdout: &out,
		Stderr: &out,
		Getenv: func(k string) string {
			if k == "USERPROFILE" || k == "HOME" || k == "LOCALAPPDATA" {
				return tmp
			}
			return ""
		},
	}
	code := run(context.Background(), []string{"--clean", "--dry-run"}, deps)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\noutput:\n%s", code, out.String())
	}
	if !strings.Contains(out.String(), "git credential-cache exit") {
		t.Fatalf("clean dry-run output missing git credential-cache exit:\n%s", out.String())
	}
}

func TestBadConfigExits2(t *testing.T) {
	badPath := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(badPath, []byte("version: 99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	deps := Deps{
		GOOS:   "windows",
		Stdout: &out,
		Stderr: &out,
	}
	if code := run(context.Background(), []string{"--config", badPath}, deps); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
}

type countingFetcher struct {
	onCall func()
}

func (c *countingFetcher) Fetch(context.Context, string, string) error {
	if c.onCall != nil {
		c.onCall()
	}
	return nil
}

type noopRunner struct{}

func (noopRunner) Run(context.Context, string, []string, installer.RunOpts) (string, error) {
	return "", nil
}

func TestRerunPreservesPlacedFilesAndMCP(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	localApp := filepath.Join(tmp, "local")
	appData := filepath.Join(tmp, "roaming")
	labkitRoot := filepath.Join(localApp, "labkit")
	if err := os.MkdirAll(labkitRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	prev := state.State{
		PlacedFiles: []string{filepath.Join(home, "work", ".env"), filepath.Join(home, ".ssh", "id_ed25519")},
		MCPIDs:      []string{"microsoft-learn"},
		PathEntries: []string{filepath.Join(home, "work", ".venv", "Scripts")},
	}
	if err := prev.Save(state.Path(labkitRoot)); err != nil {
		t.Fatal(err)
	}

	// Minimal manifest using only a system-detected tool so live execute succeeds with noopRunner
	cfgPath := filepath.Join(tmp, "m.yaml")
	cfgYAML := `version: 1
settings:
  install_root: "{LOCALAPPDATA}/labkit"
  workspace: "{HOME}/work"
  venv: "{WORKSPACE}/.venv"
tools:
  - id: git
    version: "1"
    detect: ["git"]
    always: true
    windows: {type: system}
    linux: {type: system}
mcp:
  - id: context7
    always: true
    server: {url: "https://mcp.context7.com/mcp"}
`
	if err := os.WriteFile(cfgPath, []byte(cfgYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	deps := Deps{
		GOOS:   "windows",
		Stdout: &out,
		Stderr: &out,
		Getenv: func(k string) string {
			switch k {
			case "USERPROFILE", "HOME":
				return home
			case "LOCALAPPDATA":
				return localApp
			case "APPDATA":
				return appData
			}
			return ""
		},
		Runner:        noopRunner{},
		LookPath:      func(string) (string, error) { return `C:\Git\cmd\git.exe`, nil },
		IsDir:         func(string) bool { return false },
		SelectPresets: func(*config.Manifest) ([]string, error) { return nil, nil },
		SelectItems:   func(*config.Manifest, []tui.Group) (config.Selection, error) { return config.Selection{}, nil },
		PromptConfirm: func(string) (bool, error) { return false, nil },
		RunProgress: func(_ []installer.Action, events <-chan installer.Event) error {
			for range events {
			}
			return nil
		},
	}

	code := run(context.Background(), []string{"--config", cfgPath}, deps)
	if code != 0 {
		t.Fatalf("exit = %d\n%s", code, out.String())
	}
	got, err := state.Load(state.Path(labkitRoot))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.PlacedFiles) != 2 {
		t.Fatalf("PlacedFiles dropped on re-run: %v", got.PlacedFiles)
	}
	if len(got.MCPIDs) != 2 {
		t.Fatalf("MCPIDs dropped on re-run: %v", got.MCPIDs)
	}
}

func TestRunCancelledProgressExits130(t *testing.T) {
	tmp := t.TempDir()
	var out bytes.Buffer
	deps := Deps{
		GOOS:   "windows",
		Stdout: &out,
		Stderr: &out,
		Getenv: func(k string) string {
			if k == "USERPROFILE" || k == "HOME" || k == "LOCALAPPDATA" || k == "APPDATA" {
				return tmp
			}
			return ""
		},
		Runner:        noopRunner{},
		LookPath:      func(string) (string, error) { return `C:\Git\cmd\git.exe`, nil },
		IsDir:         func(string) bool { return false },
		SelectPresets: func(*config.Manifest) ([]string, error) { return nil, nil },
		SelectItems:   func(*config.Manifest, []tui.Group) (config.Selection, error) { return config.Selection{}, nil },
		RunProgress: func(_ []installer.Action, events <-chan installer.Event) error {
			go func() {
				for range events {
				}
			}()
			return tui.ErrCancelled
		},
	}
	if code := run(context.Background(), nil, deps); code != 130 {
		t.Fatalf("exit code = %d, want 130", code)
	}
}
