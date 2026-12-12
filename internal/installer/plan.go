package installer

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/r2415/setting/internal/config"
)

// Target configures OS, expanded placeholder vars, cache directory, and detected tools for BuildPlan.
type Target struct {
	GOOS     string
	Vars     config.Vars
	CacheDir string
	Detected map[string]string
}

func osPath(p, goos string) string {
	if goos == "windows" {
		return strings.ReplaceAll(p, "/", `\`)
	}
	return strings.ReplaceAll(p, `\`, "/")
}

func shortSHA(sha string) string {
	if sha == "skip" || sha == "" {
		return "UNVERIFIED"
	}
	if len(sha) > 12 {
		return "sha256 " + sha[:12] + "..."
	}
	return "sha256 " + sha
}

func runCmd(ctx context.Context, env *Env, name string, args []string, extraEnv []string) error {
	if env == nil || env.Runner == nil {
		return fmt.Errorf("no command runner configured for %s", name)
	}
	out, err := env.Runner.Run(ctx, name, args, RunOpts{Env: extraEnv})
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg != "" {
			return fmt.Errorf("%s: %w (%s)", name, err, msg)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// BuildPlan translates manifest + resolved selection + target OS into an executable DAG of Actions.
func BuildPlan(m *config.Manifest, sel config.Selection, t Target) ([]Action, error) {
	vars := make(config.Vars)
	if t.Vars != nil {
		maps.Copy(vars, t.Vars)
	}

	toolByID := make(map[string]config.Tool, len(m.Tools))
	for _, tl := range m.Tools {
		toolByID[tl.ID] = tl
	}
	pyByName := make(map[string]config.PythonPkg, len(m.Python))
	for _, p := range m.Python {
		pyByName[p.Name] = p
	}

	// Pre-populate {BIN:<toolID>} placeholders before expanding downstream actions.
	for _, id := range sel.Tools {
		tl, ok := toolByID[id]
		if !ok {
			return nil, fmt.Errorf("unknown selected tool %q", id)
		}
		art := m.ArtifactFor(tl, t.GOOS)
		if art == nil {
			return nil, fmt.Errorf("tool %q has no artifact for %q", id, t.GOOS)
		}
		if dir := t.Detected[id]; dir != "" {
			vars["BIN:"+id] = osPath(dir, t.GOOS)
		} else {
			switch art.Type {
			case "zip", "tar.gz":
				bin := vars["INSTALL_ROOT"] + "/tools/" + id
				if art.Bin != "" {
					bin += "/" + strings.TrimLeft(art.Bin, "/")
				}
				vars["BIN:"+id] = osPath(bin, t.GOOS)
			case "script":
				if art.Bin != "" {
					if strings.Contains(art.Bin, "{") {
						exp, err := config.Expand(art.Bin, vars)
						if err != nil {
							return nil, err
						}
						vars["BIN:"+id] = osPath(exp, t.GOOS)
					} else {
						vars["BIN:"+id] = osPath(vars["INSTALL_ROOT"]+"/tools/"+id+"/"+strings.TrimLeft(art.Bin, "/"), t.GOOS)
					}
				}
			}
		}
		if t.Vars != nil && vars["BIN:"+id] != "" {
			t.Vars["BIN:"+id] = vars["BIN:"+id]
		}
	}

	var actions []Action
	var toolActionIDs []string
	var pathDirs []string
	seenDir := make(map[string]bool)
	addPathDir := func(d string) {
		if d == "" {
			return
		}
		key := d
		if t.GOOS == "windows" {
			key = strings.ToLower(d)
		}
		if !seenDir[key] {
			seenDir[key] = true
			pathDirs = append(pathDirs, d)
		}
	}

	installRootOS := osPath(vars["INSTALL_ROOT"], t.GOOS)
	tmpDirOS := osPath(vars["INSTALL_ROOT"]+"/tmp", t.GOOS)
	cacheDirOS := osPath(t.CacheDir, t.GOOS)

	for _, id := range sel.Tools {
		tl := toolByID[id]
		art := m.ArtifactFor(tl, t.GOOS)
		actionID := "tool:" + id
		toolActionIDs = append(toolActionIDs, actionID)

		if detDir := t.Detected[id]; detDir != "" {
			detOS := osPath(detDir, t.GOOS)
			addPathDir(detOS)
			actions = append(actions, Action{
				ID:   actionID,
				Desc: []string{fmt.Sprintf("reuse %s at %s", id, detOS)},
			})
			continue
		}

		addPathDir(vars["BIN:"+id])

		switch art.Type {
		case "zip", "tar.gz":
			destOS := osPath(vars["INSTALL_ROOT"]+"/tools/"+id, t.GOOS)
			artCopy := *art
			verCopy := tl.Version
			idCopy := id
			actions = append(actions, Action{
				ID:   actionID,
				Desc: []string{fmt.Sprintf("download %s -> %s (%s)", art.URL, destOS, shortSHA(art.SHA256))},
				Do: func(ctx context.Context, env *Env) error {
					return InstallTool(ctx, env, artCopy, idCopy, verCopy, cacheDirOS, tmpDirOS, destOS)
				},
			})
		case "script":
			var prog string
			var args []string
			if t.GOOS == "windows" {
				prog = "powershell"
				args = []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", fmt.Sprintf("irm %s | iex", art.URL)}
			} else {
				prog = "sh"
				args = []string{"-c", fmt.Sprintf("curl -fsSL %s | sh", art.URL)}
			}
			actions = append(actions, Action{
				ID:   actionID,
				Desc: []string{FormatCommand(t.GOOS, prog, args...)},
				Do: func(ctx context.Context, env *Env) error {
					return runCmd(ctx, env, prog, args, nil)
				},
			})
		case "system":
			idCopy := id
			actions = append(actions, Action{
				ID:   actionID,
				Desc: []string{fmt.Sprintf("system tool %s (not detected; install via package manager)", id)},
				Do: func(context.Context, *Env) error {
					return fmt.Errorf("install %s with your package manager", idCopy)
				},
			})
		}
	}

	if vars["VENV"] != "" {
		if t.GOOS == "windows" {
			addPathDir(osPath(vars["VENV"]+"/Scripts", t.GOOS))
		} else {
			addPathDir(osPath(vars["VENV"]+"/bin", t.GOOS))
		}
	}

	// path action
	var pathDesc []string
	for _, d := range pathDirs {
		pathDesc = append(pathDesc, "add to user PATH: "+d)
	}
	envFileName := "env.sh"
	if t.GOOS == "windows" {
		envFileName = "env.ps1"
	}
	envFileOS := osPath(vars["INSTALL_ROOT"]+"/"+envFileName, t.GOOS)
	pathDesc = append(pathDesc, "write "+envFileOS)

	envVars := map[string]string{}
	if t.CacheDir != "" {
		envVars["UV_CACHE_DIR"] = osPath(t.CacheDir+"/uv", t.GOOS)
	}
	pathDirsCopy := append([]string(nil), pathDirs...)
	goosCopy := t.GOOS
	actions = append(actions, Action{
		ID:    "path",
		Needs: append([]string(nil), toolActionIDs...),
		Desc:  pathDesc,
		Do: func(ctx context.Context, env *Env) error {
			if err := os.MkdirAll(installRootOS, 0o755); err != nil {
				return err
			}
			var content []byte
			if goosCopy == "windows" {
				content = RenderEnvPS1(pathDirsCopy, envVars)
			} else {
				content = RenderEnvSh(pathDirsCopy, envVars)
			}
			if err := os.WriteFile(envFileOS, content, 0o644); err != nil {
				return err
			}
			for k, v := range envVars {
				_ = os.Setenv(k, v)
			}
			return SetUserPath(pathDirsCopy)
		},
	})

	// git:config action
	hasGitConfig := m.Settings.Git.Name != "" || m.Settings.Git.Email != ""
	if hasGitConfig {
		g := m.Settings.Git
		branch := g.DefaultBranch
		if branch == "" {
			branch = "main"
		}
		autocrlf := "false"
		if g.AutoCRLF {
			autocrlf = "true"
		}
		cmds := [][]string{
			{"config", "--global", "user.name", g.Name},
			{"config", "--global", "user.email", g.Email},
			{"config", "--global", "init.defaultBranch", branch},
			{"config", "--global", "core.autocrlf", autocrlf},
			{"config", "--global", "--replace-all", "credential.helper", ""},
			{"config", "--global", "--add", "credential.helper", "cache --timeout=14400"},
		}
		var gitDesc []string
		for _, c := range cmds {
			gitDesc = append(gitDesc, FormatCommand(t.GOOS, "git", c...))
		}
		actions = append(actions, Action{
			ID:    "git:config",
			Needs: []string{"path"},
			Desc:  gitDesc,
			Do: func(ctx context.Context, env *Env) error {
				for _, c := range cmds {
					if err := runCmd(ctx, env, "git", c, nil); err != nil {
						return err
					}
				}
				return nil
			},
		})
	}

	// python:venv + python:pkgs:*
	if len(sel.Python) > 0 || vars["VENV"] != "" {
		pyVer := m.Settings.PythonVersion
		if pyVer == "" {
			pyVer = "3.13"
		}
		venvOS := osPath(vars["VENV"], t.GOOS)
		venvArgs := []string{"venv", "--python", pyVer, venvOS}
		actions = append(actions, Action{
			ID:    "python:venv",
			Needs: []string{"path"},
			Desc:  []string{FormatCommand(t.GOOS, "uv", venvArgs...)},
			Do: func(ctx context.Context, env *Env) error {
				if _, err := os.Stat(filepath.Join(venvOS, "pyvenv.cfg")); err == nil {
					return nil
				}
				return runCmd(ctx, env, "uv", venvArgs, nil)
			},
		})

		var defaultPkgs []string
		var indexOrder []string
		byIndex := make(map[string][]string)
		for _, name := range sel.Python {
			pkg, ok := pyByName[name]
			if !ok {
				return nil, fmt.Errorf("unknown python package %q", name)
			}
			if pkg.IndexURL == "" {
				defaultPkgs = append(defaultPkgs, pkg.Name)
			} else {
				if _, seen := byIndex[pkg.IndexURL]; !seen {
					indexOrder = append(indexOrder, pkg.IndexURL)
				}
				byIndex[pkg.IndexURL] = append(byIndex[pkg.IndexURL], pkg.Name)
			}
		}

		var uvEnv []string
		if uvCache, ok := envVars["UV_CACHE_DIR"]; ok {
			uvEnv = append(os.Environ(), "UV_CACHE_DIR="+uvCache)
		}

		if len(defaultPkgs) > 0 {
			args := append([]string{"pip", "install", "--python", venvOS}, defaultPkgs...)
			actions = append(actions, Action{
				ID:    "python:pkgs:default",
				Needs: []string{"python:venv"},
				Desc:  []string{FormatCommand(t.GOOS, "uv", args...)},
				Do: func(ctx context.Context, env *Env) error {
					return runCmd(ctx, env, "uv", args, uvEnv)
				},
			})
		}
		for i, idxURL := range indexOrder {
			pkgs := byIndex[idxURL]
			args := append([]string{"pip", "install", "--python", venvOS, "--index-url", idxURL}, pkgs...)
			actions = append(actions, Action{
				ID:    "python:pkgs:" + strconv.Itoa(i),
				Needs: []string{"python:venv"},
				Desc:  []string{FormatCommand(t.GOOS, "uv", args...)},
				Do: func(ctx context.Context, env *Env) error {
					return runCmd(ctx, env, "uv", args, uvEnv)
				},
			})
		}
	}

	// vscode:extensions
	if len(sel.Extensions) > 0 {
		args := make([]string, 0, len(sel.Extensions)*2+1)
		for _, ext := range sel.Extensions {
			args = append(args, "--install-extension", ext)
		}
		args = append(args, "--force")
		actions = append(actions, Action{
			ID:    "vscode:extensions",
			Needs: []string{"path"},
			Desc:  []string{FormatCommand(t.GOOS, "code", args...)},
			Do: func(ctx context.Context, env *Env) error {
				return runCmd(ctx, env, "code", args, nil)
			},
		})
	}

	extra, err := buildExtraActions(m, sel, t, vars, hasGitConfig)
	if err != nil {
		return nil, err
	}
	actions = append(actions, extra...)

	return actions, nil
}
