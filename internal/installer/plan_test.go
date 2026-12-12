package installer

import (
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r2415/setting/internal/config"
)

var updateGolden = flag.Bool("update", false, "update golden test files")

func loadFixtureManifest(t *testing.T) *config.Manifest {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := config.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func fixedVars(goos string) config.Vars {
	getenv := func(k string) string {
		if goos == "windows" {
			switch k {
			case "USERPROFILE", "HOME":
				return "C:/Users/u"
			case "LOCALAPPDATA":
				return "C:/Users/u/AppData/Local"
			case "APPDATA":
				return "C:/Users/u/AppData/Roaming"
			}
		} else {
			if k == "HOME" {
				return "/home/u"
			}
		}
		return ""
	}
	m := &config.Manifest{
		Settings: config.Settings{
			InstallRoot: "{LOCALAPPDATA}/labkit",
			Workspace:   "{HOME}/work",
			Venv:        "{WORKSPACE}/.venv",
		},
	}
	return config.DefaultVars(goos, getenv, m, "")
}

func formatPlanGolden(actions []Action) string {
	var b strings.Builder
	for _, a := range actions {
		b.WriteString(a.ID)
		b.WriteByte('\n')
		for _, line := range a.Desc {
			b.WriteString("  ")
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func assertGolden(t *testing.T, path, got string) {
	t.Helper()
	if *updateGolden {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	wantBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (run with -update)", path, err)
	}
	want := strings.ReplaceAll(string(wantBytes), "\r\n", "\n")
	if got != want {
		t.Fatalf("golden mismatch (%s):\n--- GOT ---\n%s\n--- WANT ---\n%s", path, got, want)
	}
}

func TestBuildPlanWindowsGolden(t *testing.T) {
	m := loadFixtureManifest(t)
	sel := m.Resolve(m.Defaults([]string{"ai"}))
	vars := fixedVars("windows")
	detected := Detect(m, sel, "windows", vars,
		func(string) (string, error) { return "", errors.New("not found") },
		func(p string) bool { return strings.HasSuffix(p, "Git/cmd") },
	)
	actions, err := BuildPlan(m, sel, Target{
		GOOS:     "windows",
		Vars:     vars,
		CacheDir: "D:/cache",
		Detected: detected,
	})
	if err != nil {
		t.Fatalf("BuildPlan failed: %v", err)
	}
	assertGolden(t, filepath.Join("testdata", "plan_windows.golden"), formatPlanGolden(actions))
}

func TestBuildPlanLinuxGolden(t *testing.T) {
	m := loadFixtureManifest(t)
	sel := m.Resolve(m.Defaults([]string{"ai"}))
	vars := fixedVars("linux")
	detected := Detect(m, sel, "linux", vars,
		func(cmd string) (string, error) {
			if cmd == "git" || cmd == "code" || cmd == "agy" {
				return "/usr/bin/" + cmd, nil
			}
			return "", errors.New("not found")
		},
		func(string) bool { return false },
	)
	actions, err := BuildPlan(m, sel, Target{
		GOOS:     "linux",
		Vars:     vars,
		CacheDir: "/mnt/usb/cache",
		Detected: detected,
	})
	if err != nil {
		t.Fatalf("BuildPlan failed: %v", err)
	}
	assertGolden(t, filepath.Join("testdata", "plan_linux.golden"), formatPlanGolden(actions))
}

func TestDetectReusesImageVSCode(t *testing.T) {
	m := loadFixtureManifest(t)
	sel := m.Resolve(config.Selection{})
	vars := fixedVars("windows")
	detected := Detect(m, sel, "windows", vars,
		func(string) (string, error) { return "", errors.New("not found") },
		func(p string) bool {
			return p == "C:/Users/u/AppData/Local/Programs/Microsoft VS Code/bin"
		},
	)
	if detected["vscode"] == "" {
		t.Fatalf("expected vscode detected, got %v", detected)
	}
	actions, err := BuildPlan(m, sel, Target{GOOS: "windows", Vars: vars, Detected: detected})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range actions {
		if a.ID == "tool:vscode" {
			found = true
			if len(a.Desc) == 0 || !strings.HasPrefix(a.Desc[0], "reuse ") {
				t.Fatalf("tool:vscode Desc = %v, want prefix 'reuse '", a.Desc)
			}
		}
	}
	if !found {
		t.Fatal("tool:vscode action missing")
	}
}

func TestPythonGroupsByIndex(t *testing.T) {
	m := loadFixtureManifest(t)
	sel := m.Resolve(m.Defaults([]string{"ai"}))
	vars := fixedVars("windows")
	actions, err := BuildPlan(m, sel, Target{GOOS: "windows", Vars: vars})
	if err != nil {
		t.Fatal(err)
	}
	var defaultLine, indexLine string
	for _, a := range actions {
		if a.ID == "python:pkgs:default" && len(a.Desc) > 0 {
			defaultLine = a.Desc[0]
		}
		if strings.HasPrefix(a.ID, "python:pkgs:") && a.ID != "python:pkgs:default" && len(a.Desc) > 0 {
			indexLine = a.Desc[0]
		}
	}
	if !strings.Contains(defaultLine, "numpy") || strings.Contains(defaultLine, "torch") {
		t.Errorf("default python line = %q", defaultLine)
	}
	if !strings.Contains(indexLine, "--index-url https://download.pytorch.org/whl/cpu") || !strings.Contains(indexLine, "torch") {
		t.Errorf("index python line = %q", indexLine)
	}
}

type fakeRunner struct {
	calls []string
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, _ RunOpts) (string, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	return "", nil
}

func TestVenvSkipIfExists(t *testing.T) {
	m := loadFixtureManifest(t)
	tmp := t.TempDir()
	vars := fixedVars("windows")
	vars["VENV"] = filepath.ToSlash(filepath.Join(tmp, "venv"))
	if err := os.MkdirAll(filepath.Join(tmp, "venv"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "venv", "pyvenv.cfg"), []byte("home = x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sel := m.Resolve(m.Defaults([]string{"ai"}))
	actions, err := BuildPlan(m, sel, Target{GOOS: "windows", Vars: vars})
	if err != nil {
		t.Fatal(err)
	}
	fr := &fakeRunner{}
	for _, a := range actions {
		if a.ID == "python:venv" {
			if err := a.Do(context.Background(), &Env{Runner: fr, GOOS: "windows"}); err != nil {
				t.Fatalf("python:venv Do failed: %v", err)
			}
		}
	}
	if len(fr.calls) != 0 {
		t.Fatalf("expected uv venv skipped when pyvenv.cfg exists, got calls: %v", fr.calls)
	}
}

func TestPlanDotfileGitInclude(t *testing.T) {
	m := loadFixtureManifest(t)
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "gitconfig"), []byte("[alias]\n\tst = status\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.Dotfiles.Source = filepath.ToSlash(srcDir)

	vars := fixedVars("windows")
	vars["INSTALL_ROOT"] = filepath.ToSlash(filepath.Join(tmp, "labkit"))
	sel := m.Resolve(config.Selection{})
	actions, err := BuildPlan(m, sel, Target{GOOS: "windows", Vars: vars})
	if err != nil {
		t.Fatal(err)
	}
	fr := &fakeRunner{}
	found := false
	for _, a := range actions {
		if a.ID == "dotfile:gitconfig" {
			found = true
			if err := a.Do(context.Background(), &Env{Runner: fr, GOOS: "windows"}); err != nil {
				t.Fatalf("dotfile:gitconfig Do failed: %v", err)
			}
		}
	}
	if !found {
		t.Fatal("dotfile:gitconfig action not found")
	}
	if len(fr.calls) != 1 || !strings.Contains(fr.calls[0], "git config --global include.path") {
		t.Fatalf("unexpected git include calls: %v", fr.calls)
	}
	if _, err := os.Stat(filepath.Join(tmp, "labkit", "gitconfig")); err != nil {
		t.Fatalf("expected written gitconfig: %v", err)
	}
}

func TestPlanMCPDescJSON(t *testing.T) {
	m := loadFixtureManifest(t)
	sel := m.Resolve(config.Selection{})
	vars := fixedVars("windows")
	actions, err := BuildPlan(m, sel, Target{GOOS: "windows", Vars: vars})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range actions {
		if a.ID == "mcp:config" {
			joined := strings.Join(a.Desc, "\n")
			if !strings.Contains(joined, `"url": "https://mcp.context7.com/mcp"`) {
				t.Errorf("mcp:config Desc missing context7 url:\n%s", joined)
			}
			if !strings.Contains(joined, `"mcp-run"`) {
				t.Errorf("mcp:config Desc missing mcp-run args:\n%s", joined)
			}
			return
		}
	}
	t.Fatal("mcp:config action missing")
}

func TestPlanRepoSkipExisting(t *testing.T) {
	m := loadFixtureManifest(t)
	tmp := t.TempDir()
	vars := fixedVars("windows")
	vars["WORKSPACE"] = filepath.ToSlash(filepath.Join(tmp, "work"))
	repoDest := filepath.Join(tmp, "work", "starter")
	if err := os.MkdirAll(repoDest, 0o755); err != nil {
		t.Fatal(err)
	}

	sel := m.Resolve(config.Selection{Repos: []string{"starter"}})
	actions, err := BuildPlan(m, sel, Target{GOOS: "windows", Vars: vars})
	if err != nil {
		t.Fatal(err)
	}
	fr := &fakeRunner{}
	found := false
	for _, a := range actions {
		if a.ID == "repo:starter" {
			found = true
			if err := a.Do(context.Background(), &Env{Runner: fr, GOOS: "windows"}); err != nil {
				t.Fatalf("repo:starter Do failed: %v", err)
			}
		}
	}
	if !found {
		t.Fatal("repo:starter action missing")
	}
	if len(fr.calls) != 0 {
		t.Fatalf("expected clone skipped for existing dest, got: %v", fr.calls)
	}
}

type failFirstRunner struct {
	calls []string
}

func (f *failFirstRunner) Run(_ context.Context, name string, args []string, _ RunOpts) (string, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if name == "agy" {
		return "", errors.New("not signed in")
	}
	return "", nil
}

func TestPlanAgySuperpowersFallback(t *testing.T) {
	m := loadFixtureManifest(t)
	tmp := t.TempDir()
	vars := fixedVars("windows")
	vars["HOME"] = filepath.ToSlash(tmp)
	sel := m.Resolve(config.Selection{})
	actions, err := BuildPlan(m, sel, Target{GOOS: "windows", Vars: vars})
	if err != nil {
		t.Fatal(err)
	}
	fr := &failFirstRunner{}
	found := false
	for _, a := range actions {
		if a.ID == "agy:superpowers" {
			found = true
			if err := a.Do(context.Background(), &Env{Runner: fr, GOOS: "windows"}); err != nil {
				t.Fatalf("agy:superpowers Do failed: %v", err)
			}
		}
	}
	if !found {
		t.Fatal("agy:superpowers action missing")
	}
	if len(fr.calls) != 2 || !strings.HasPrefix(fr.calls[0], "agy plugin install superpowers") || !strings.HasPrefix(fr.calls[1], "git clone https://github.com/obra/superpowers.git") {
		t.Fatalf("unexpected fallback calls: %v", fr.calls)
	}
}

func TestPlanAgySuperpowersNeedsPath(t *testing.T) {
	m := loadFixtureManifest(t)
	sel := m.Resolve(config.Selection{})
	actions, err := BuildPlan(m, sel, Target{GOOS: "windows", Vars: fixedVars("windows")})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range actions {
		if a.ID == "agy:superpowers" {
			if len(a.Needs) != 1 || a.Needs[0] != "path" {
				t.Fatalf("agy:superpowers Needs = %v, want [path]", a.Needs)
			}
			return
		}
	}
	t.Fatal("agy:superpowers missing")
}

type envCaptureRunner struct {
	lastEnv []string
}

func (e *envCaptureRunner) Run(_ context.Context, _ string, _ []string, opts RunOpts) (string, error) {
	e.lastEnv = append([]string(nil), opts.Env...)
	return "", nil
}

func TestPythonPkgsUsesRuntimeEnv(t *testing.T) {
	m := loadFixtureManifest(t)
	sel := m.Resolve(m.Defaults([]string{"ai"}))
	actions, err := BuildPlan(m, sel, Target{GOOS: "windows", Vars: fixedVars("windows"), CacheDir: "D:/cache"})
	if err != nil {
		t.Fatal(err)
	}
	// Mutate PATH AFTER BuildPlan to simulate path.Do updating process PATH at runtime
	t.Setenv("LABKIT_RUNTIME_TEST", "updated-at-runtime")
	er := &envCaptureRunner{}
	for _, a := range actions {
		if a.ID == "python:pkgs:default" {
			if err := a.Do(context.Background(), &Env{Runner: er, GOOS: "windows"}); err != nil {
				t.Fatal(err)
			}
			joined := strings.Join(er.lastEnv, "\n")
			if !strings.Contains(joined, "LABKIT_RUNTIME_TEST=updated-at-runtime") {
				t.Fatalf("python:pkgs Do captured stale env before path.Do:\n%s", joined)
			}
			return
		}
	}
	t.Fatal("python:pkgs:default missing")
}

func TestPlanDotfileCopyIdempotentPreservesBak(t *testing.T) {
	m := loadFixtureManifest(t)
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := []byte("[]\n")
	if err := os.WriteFile(filepath.Join(srcDir, "keybindings.json"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	m.Dotfiles.Source = filepath.ToSlash(srcDir)
	m.Dotfiles.Items = append(m.Dotfiles.Items, config.Dotfile{
		ID:       "kb",
		Src:      "keybindings.json",
		Dest:     "{VSCODE_USER}/keybindings.json",
		Strategy: "copy",
		Always:   true,
	})

	vars := fixedVars("windows")
	vars["VSCODE_USER"] = filepath.ToSlash(filepath.Join(tmp, "vscode"))
	dest := filepath.Join(tmp, "vscode", "keybindings.json")
	bak := dest + ".bak"
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bak, []byte("original-user-bak"), 0o644); err != nil {
		t.Fatal(err)
	}

	sel := m.Resolve(config.Selection{})
	actions, err := BuildPlan(m, sel, Target{GOOS: "windows", Vars: vars})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range actions {
		if a.ID == "dotfile:kb" {
			if err := a.Do(context.Background(), &Env{GOOS: "windows"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	gotBak, err := os.ReadFile(bak)
	if err != nil || string(gotBak) != "original-user-bak" {
		t.Fatalf("expected .bak preserved on idempotent re-run, got %q err=%v", gotBak, err)
	}
}
