package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/r2415/setting"
	"github.com/r2415/setting/internal/cleaner"
	"github.com/r2415/setting/internal/config"
	"github.com/r2415/setting/internal/installer"
	"github.com/r2415/setting/internal/secrets"
	"github.com/r2415/setting/internal/state"
	"github.com/r2415/setting/internal/tui"
)

var version = "dev"

// Deps bundles external dependencies so run can be unit-tested cleanly.
type Deps struct {
	GOOS             string
	Stdin            io.Reader
	Stdout           io.Writer
	Stderr           io.Writer
	Getenv           func(string) string
	Runner           installer.Runner
	Fetcher          installer.Fetcher
	LookPath         func(string) (string, error)
	IsDir            func(string) bool
	SelectPresets    func(*config.Manifest) ([]string, error)
	SelectItems      func(*config.Manifest, []tui.Group) (config.Selection, error)
	PromptConfirm    func(string) (bool, error)
	PromptPassphrase func(string) (string, error)
	RunProgress      func([]installer.Action, <-chan installer.Event) error
}

func fillDeps(d Deps) Deps {
	if d.GOOS == "" {
		d.GOOS = runtime.GOOS
	}
	if d.Stdin == nil {
		d.Stdin = os.Stdin
	}
	if d.Stdout == nil {
		d.Stdout = os.Stdout
	}
	if d.Stderr == nil {
		d.Stderr = os.Stderr
	}
	if d.Getenv == nil {
		d.Getenv = os.Getenv
	}
	if d.Runner == nil {
		d.Runner = installer.ExecRunner{}
	}
	if d.Fetcher == nil {
		d.Fetcher = installer.HTTPFetcher{Version: version}
	}
	if d.LookPath == nil {
		d.LookPath = exec.LookPath
	}
	if d.IsDir == nil {
		d.IsDir = func(p string) bool {
			info, err := os.Stat(filepath.FromSlash(p))
			return err == nil && info.IsDir()
		}
	}
	if d.SelectPresets == nil {
		d.SelectPresets = tui.SelectPresets
	}
	if d.SelectItems == nil {
		d.SelectItems = tui.SelectItems
	}
	if d.PromptConfirm == nil {
		d.PromptConfirm = tui.PromptConfirm
	}
	if d.PromptPassphrase == nil {
		d.PromptPassphrase = tui.PromptPassphrase
	}
	if d.RunProgress == nil {
		d.RunProgress = defaultRunProgress(d.Stdout)
	}
	return d
}

func defaultRunProgress(w io.Writer) func([]installer.Action, <-chan installer.Event) error {
	return func(actions []installer.Action, events <-chan installer.Event) error {
		fi, err := os.Stdin.Stat()
		if err == nil && (fi.Mode()&os.ModeCharDevice) != 0 {
			prog := tea.NewProgram(tui.NewProgressModel(actions, events))
			_, err := prog.Run()
			return err
		}
		for ev := range events {
			switch ev.Status {
			case installer.Done:
				fmt.Fprintf(w, "  [OK] %s\n", ev.ID)
			case installer.Failed:
				fmt.Fprintf(w, "  [FAIL] %s: %s\n", ev.ID, ev.Msg)
			case installer.Skipped:
				fmt.Fprintf(w, "  [SKIP] %s: %s\n", ev.ID, ev.Msg)
			}
		}
		return nil
	}
}

func osPath(p, goos string) string {
	if goos == "windows" {
		return strings.ReplaceAll(p, "/", `\`)
	}
	return strings.ReplaceAll(p, `\`, "/")
}

func printPlan(w io.Writer, actions []installer.Action) {
	for _, a := range actions {
		fmt.Fprintln(w, a.ID)
		for _, line := range a.Desc {
			fmt.Fprintf(w, "  %s\n", line)
		}
	}
}

func executeActions(ctx context.Context, actions []installer.Action, env *installer.Env, jobs int, d Deps) installer.Result {
	events := make(chan installer.Event, len(actions)*3+4)
	doneUI := make(chan error, 1)
	go func() {
		doneUI <- d.RunProgress(actions, events)
	}()
	res := installer.Execute(ctx, actions, env, jobs, events)
	_ = <-doneUI
	return res
}

func copySelfToBin(dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o755)
}

func run(ctx context.Context, args []string, deps Deps) int {
	d := fillDeps(deps)

	if len(args) > 0 && args[0] == "mcp-run" {
		if len(args) < 2 || args[1] != "github" {
			fmt.Fprintln(d.Stderr, "usage: labkit mcp-run github --server <path>")
			return 2
		}
		fs := flag.NewFlagSet("mcp-run", flag.ContinueOnError)
		fs.SetOutput(d.Stderr)
		srv := fs.String("server", "", "path to github-mcp-server binary")
		if err := fs.Parse(args[2:]); err != nil {
			return 2
		}
		if err := installer.RunGitHubMCP(ctx, d.Runner, *srv, d.Stdin, d.Stdout, d.Stderr); err != nil {
			fmt.Fprintln(d.Stderr, err)
			return 1
		}
		return 0
	}

	fs := flag.NewFlagSet("labkit", flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	cfgFlag := fs.String("config", "", "path or URL to manifest.yaml")
	cacheFlag := fs.String("cache-dir", "", "cache directory for archives and uv wheels")
	dryRun := fs.Bool("dry-run", false, "print planned actions without modifying the system")
	cleanMode := fs.Bool("clean", false, "wipe ephemeral secrets, tools, PATH entries, and credentials")
	jobs := fs.Int("jobs", 4, "max concurrent tasks")
	showVer := fs.Bool("version", false, "print labkit version")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *showVer {
		fmt.Fprintf(d.Stdout, "labkit %s\n", version)
		return 0
	}

	fetchBytes := func(u string) ([]byte, error) {
		resp, err := http.Get(u) //nolint:gosec
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, u)
		}
		return io.ReadAll(resp.Body)
	}

	m, err := config.Load(*cfgFlag, setting.DefaultManifest, fetchBytes)
	if err != nil {
		fmt.Fprintf(d.Stderr, "config error: %v\n", err)
		return 2
	}
	if err := m.Validate(d.GOOS); err != nil {
		fmt.Fprintf(d.Stderr, "invalid manifest: %v\n", err)
		return 2
	}

	vars := config.DefaultVars(d.GOOS, d.Getenv, m, "")
	installRootOS := osPath(vars["INSTALL_ROOT"], d.GOOS)
	homeOS := osPath(vars["HOME"], d.GOOS)
	env := &installer.Env{Runner: d.Runner, Fetcher: d.Fetcher, GOOS: d.GOOS}

	if *cleanMode {
		st, err := state.Load(state.Path(installRootOS))
		if err != nil {
			fmt.Fprintf(d.Stderr, "warning: could not read state.json: %v\n", err)
		}
		actions := cleaner.BuildCleanPlan(st, installer.Target{
			GOOS:     d.GOOS,
			Vars:     vars,
			CacheDir: *cacheFlag,
		})
		if *dryRun {
			printPlan(d.Stdout, actions)
			return 0
		}
		res := executeActions(ctx, actions, env, *jobs, d)
		_ = os.Remove(state.Path(installRootOS))
		if len(res.Failed) > 0 {
			fmt.Fprintf(d.Stderr, "clean failed tasks: %v\n", res.Failed)
			return 1
		}
		fmt.Fprintln(d.Stdout, "Clean completed.")
		return 0
	}

	presets, err := d.SelectPresets(m)
	if err != nil {
		if errors.Is(err, tui.ErrCancelled) {
			return 130
		}
		fmt.Fprintf(d.Stderr, "preset selection error: %v\n", err)
		return 1
	}

	defaults := m.Defaults(presets)
	groups := tui.BuildGroups(m, defaults)
	chosen, err := d.SelectItems(m, groups)
	if err != nil {
		if errors.Is(err, tui.ErrCancelled) {
			return 130
		}
		fmt.Fprintf(d.Stderr, "item selection error: %v\n", err)
		return 1
	}

	sel := m.Resolve(chosen)
	detected := installer.Detect(m, sel, d.GOOS, vars, d.LookPath, d.IsDir)
	target := installer.Target{
		GOOS:     d.GOOS,
		Vars:     vars,
		CacheDir: *cacheFlag,
		Detected: detected,
	}
	actions, err := installer.BuildPlan(m, sel, target)
	if err != nil {
		fmt.Fprintf(d.Stderr, "plan error: %v\n", err)
		return 2
	}

	if *dryRun {
		printPlan(d.Stdout, actions)
		fmt.Fprintln(d.Stdout, "tail:auth")
		fmt.Fprintln(d.Stdout, "  gh auth login --web -p https")
		fmt.Fprintln(d.Stdout, "  gh auth setup-git")
		if m.Secrets.Repo != "" && len(m.Secrets.Files) > 0 {
			fmt.Fprintln(d.Stdout, "tail:secrets")
			fmt.Fprintf(d.Stdout, "  gh repo clone %s <tmp> -- --depth 1\n", m.Secrets.Repo)
			for _, sf := range m.Secrets.Files {
				destExp, _ := config.Expand(sf.Dest, vars)
				op := "copy"
				if strings.HasSuffix(sf.Src, ".age") {
					op = "decrypt"
				}
				fmt.Fprintf(d.Stdout, "  %s %s -> %s\n", op, sf.Src, osPath(destExp, d.GOOS))
			}
		}
		return 0
	}

	if err := copySelfToBin(osPath(vars["LABKIT_EXE"], d.GOOS)); err != nil {
		fmt.Fprintf(d.Stderr, "warning: could not copy labkit to bin: %v\n", err)
	}

	res := executeActions(ctx, actions, env, *jobs, d)

	var pathEntries []string
	if vars["VENV"] != "" {
		if d.GOOS == "windows" {
			pathEntries = append(pathEntries, osPath(vars["VENV"]+"/Scripts", d.GOOS))
		} else {
			pathEntries = append(pathEntries, osPath(vars["VENV"]+"/bin", d.GOOS))
		}
	}
	st := state.State{
		MCPIDs:      sel.MCP,
		PathEntries: pathEntries,
	}
	_ = st.Save(state.Path(installRootOS))

	// Verification summary
	pluginDir := filepath.Join(homeOS, ".gemini", "config", "plugins", "superpowers")
	checks := []installer.Check{
		{Label: "VS Code (code)", Cmd: "code", Args: []string{"--version"}},
		{Label: "Git", Cmd: "git", Args: []string{"--version"}},
		{Label: "Python", Cmd: "python", Args: []string{"--version"}},
		{Label: "Node.js", Cmd: "node", Args: []string{"--version"}},
		{Label: "npm", Cmd: "npm", Args: []string{"--version"}},
		{Label: "GitHub CLI", Cmd: "gh", Args: []string{"--version"}},
		{Label: "uv", Cmd: "uv", Args: []string{"--version"}},
		{Label: "Antigravity", Cmd: "agy", Args: []string{"--version"}},
		{Label: "superpowers", Dir: pluginDir},
	}
	rows := installer.Summarize(ctx, d.Runner, checks)
	if gn, err := d.Runner.Run(ctx, "git", []string{"config", "--global", "user.name"}, installer.RunOpts{}); err == nil {
		ge, _ := d.Runner.Run(ctx, "git", []string{"config", "--global", "user.email"}, installer.RunOpts{})
		rows = append(rows, installer.Row{Tool: "Git Identity", Status: fmt.Sprintf("%s <%s>", strings.TrimSpace(gn), strings.TrimSpace(ge))})
	}

	fmt.Fprintln(d.Stdout, "\n=== Environment Summary ===")
	tw := tabwriter.NewWriter(d.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "Tool\tStatus")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\n", r.Tool, r.Status)
	}
	_ = tw.Flush()

	// Interactive tail: gh login + encrypted secrets
	ghAuthed := false
	if _, err := d.Runner.Run(ctx, "gh", []string{"auth", "status"}, installer.RunOpts{}); err == nil {
		ghAuthed = true
	} else {
		ok, err := d.PromptConfirm("GitHub CLI is not logged in. Launch browser login (gh auth login) now?")
		if err == nil && ok {
			if _, err := d.Runner.Run(ctx, "gh", []string{"auth", "login", "--web", "-p", "https"}, installer.RunOpts{Stdin: d.Stdin, Stdout: d.Stdout, Stderr: d.Stderr}); err == nil {
				_, _ = d.Runner.Run(ctx, "gh", []string{"auth", "setup-git"}, installer.RunOpts{})
				ghAuthed = true
			}
		}
	}

	if m.Secrets.Repo != "" && len(m.Secrets.Files) > 0 {
		if !ghAuthed {
			fmt.Fprintln(d.Stderr, "warning: GitHub CLI not authenticated; skipping private secrets repo")
		} else {
			secTmp, err := os.MkdirTemp("", "labkit-secrets-*")
			if err != nil {
				fmt.Fprintf(d.Stderr, "warning: secrets temp dir: %v\n", err)
			} else {
				if err := secrets.Fetch(ctx, d.Runner, m.Secrets.Repo, secTmp); err != nil {
					fmt.Fprintf(d.Stderr, "warning: secrets repo %s skipped (%v)\n", m.Secrets.Repo, err)
				} else {
					pass, err := d.PromptPassphrase("Enter age passphrase for secrets (blank to skip)")
					if err == nil && pass != "" {
						placed, err := secrets.Place(secTmp, m.Secrets.Files, vars, d.GOOS, pass, d.Runner)
						if err != nil {
							fmt.Fprintf(d.Stderr, "warning: secrets placement error: %v\n", err)
						}
						if len(placed) > 0 {
							st.PlacedFiles = append(st.PlacedFiles, placed...)
							_ = st.Save(state.Path(installRootOS))
						}
					}
				}
				_ = os.RemoveAll(secTmp)
			}
		}
	}

	fmt.Fprintln(d.Stdout, "\nNext steps:")
	fmt.Fprintln(d.Stdout, `  - Run "agy" in terminal if Antigravity account sign-in is needed.`)
	if d.Getenv("LABKIT_BOOTSTRAP") != "1" {
		if d.GOOS == "windows" {
			fmt.Fprintf(d.Stdout, "  - Load PATH in this shell: . %q\n", osPath(vars["INSTALL_ROOT"]+"/env.ps1", d.GOOS))
		} else {
			fmt.Fprintf(d.Stdout, "  - Load PATH in this shell: source %q\n", osPath(vars["INSTALL_ROOT"]+"/env.sh", d.GOOS))
		}
	}

	if len(res.Failed) > 0 {
		fmt.Fprintf(d.Stderr, "\nFailed tasks: %v\n", res.Failed)
		if len(res.Skipped) > 0 {
			fmt.Fprintf(d.Stderr, "Skipped tasks: %v\n", res.Skipped)
		}
		return 1
	}
	return 0
}
