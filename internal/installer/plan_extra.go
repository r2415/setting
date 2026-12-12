package installer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/r2415/setting"
	"github.com/r2415/setting/internal/config"
	"github.com/r2415/setting/internal/jsonc"
)

func expandPathValue(raw string, vars config.Vars, goos string) (string, error) {
	isPathLike := strings.HasPrefix(raw, "{HOME}") ||
		strings.HasPrefix(raw, "{LOCALAPPDATA}") ||
		strings.HasPrefix(raw, "{INSTALL_ROOT}") ||
		strings.HasPrefix(raw, "{WORKSPACE}") ||
		strings.HasPrefix(raw, "{VENV}") ||
		strings.HasPrefix(raw, "{VSCODE_USER}") ||
		strings.HasPrefix(raw, "{LABKIT_EXE}") ||
		strings.HasPrefix(raw, "{BIN:") ||
		(len(raw) >= 2 && raw[1] == ':')

	exp, err := config.Expand(raw, vars)
	if err != nil {
		return "", err
	}
	if isPathLike {
		return osPath(exp, goos), nil
	}
	return exp, nil
}

func readDotfileBytes(ctx context.Context, env *Env, source, srcRel, goos string) ([]byte, error) {
	if source == "" {
		cleanRel := strings.TrimLeft(srcRel, "/")
		return fs.ReadFile(setting.Dotfiles, path.Join("dotfiles", cleanRel))
	}
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		if env == nil || env.Fetcher == nil {
			return nil, fmt.Errorf("no fetcher configured for dotfile %q", srcRel)
		}
		tmpFile := filepath.Join(os.TempDir(), "labkit-dotfile-"+filepath.Base(srcRel))
		if err := env.Fetcher.Fetch(ctx, strings.TrimRight(source, "/")+"/"+strings.TrimLeft(srcRel, "/"), tmpFile); err != nil {
			return nil, err
		}
		defer os.Remove(tmpFile)
		return os.ReadFile(tmpFile)
	}
	localPath := filepath.Join(osPath(source, goos), filepath.FromSlash(strings.TrimLeft(srcRel, "/")))
	return os.ReadFile(localPath)
}

func backupIfExists(p string) error {
	b, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return os.WriteFile(p+".bak", b, 0o644)
}

func buildExtraActions(m *config.Manifest, sel config.Selection, t Target, vars config.Vars, hasGitConfig bool) ([]Action, error) {
	var actions []Action

	dotByID := make(map[string]config.Dotfile, len(m.Dotfiles.Items))
	for _, d := range m.Dotfiles.Items {
		dotByID[d.ID] = d
	}
	repoByID := make(map[string]config.Repo, len(m.Repos))
	for _, r := range m.Repos {
		repoByID[r.ID] = r
	}
	mcpByID := make(map[string]config.MCPServer, len(m.MCP))
	for _, s := range m.MCP {
		mcpByID[s.ID] = s
	}

	dotSource := m.Dotfiles.Source
	if dotSource != "" {
		var err error
		dotSource, err = config.Expand(dotSource, vars)
		if err != nil {
			return nil, err
		}
	}

	for _, id := range sel.Dotfiles {
		d, ok := dotByID[id]
		if !ok {
			return nil, fmt.Errorf("unknown dotfile %q", id)
		}
		destExp, err := config.Expand(d.Dest, vars)
		if err != nil {
			return nil, err
		}
		destOS := osPath(destExp, t.GOOS)
		needs := []string{"path"}
		if d.Strategy == "git-include" && hasGitConfig {
			needs = append(needs, "git:config")
		}

		var desc []string
		switch d.Strategy {
		case "merge-json":
			desc = []string{fmt.Sprintf("merge json %s -> %s", d.Src, destOS)}
		case "copy":
			desc = []string{fmt.Sprintf("copy %s -> %s", d.Src, destOS)}
		case "git-include":
			desc = []string{
				fmt.Sprintf("write %s", destOS),
				FormatCommand(t.GOOS, "git", "config", "--global", "include.path", destOS),
			}
		}

		dCopy := d
		srcBase := dotSource
		goosCopy := t.GOOS
		actions = append(actions, Action{
			ID:    "dotfile:" + id,
			Needs: needs,
			Desc:  desc,
			Do: func(ctx context.Context, env *Env) error {
				srcBytes, err := readDotfileBytes(ctx, env, srcBase, dCopy.Src, goosCopy)
				if err != nil {
					return err
				}
				if err := os.MkdirAll(filepath.Dir(destOS), 0o755); err != nil {
					return err
				}
				switch dCopy.Strategy {
				case "merge-json":
					var defaults map[string]any
					if err := json.Unmarshal(jsonc.Strip(srcBytes), &defaults); err != nil {
						return fmt.Errorf("parse dotfile defaults %s: %w", dCopy.Src, err)
					}
					existing, err := os.ReadFile(destOS)
					if err != nil && !errors.Is(err, os.ErrNotExist) {
						return err
					}
					merged, invalid, err := jsonc.MergeMissing(existing, defaults)
					if err != nil {
						return err
					}
					if invalid && len(existing) > 0 {
						if err := os.WriteFile(destOS+".bak", existing, 0o644); err != nil {
							return err
						}
					}
					return os.WriteFile(destOS, merged, 0o644)
				case "copy":
					if existing, err := os.ReadFile(destOS); err == nil && bytes.Equal(existing, srcBytes) {
						return nil
					}
					if err := backupIfExists(destOS); err != nil {
						return err
					}
					return os.WriteFile(destOS, srcBytes, 0o644)
				case "git-include":
					if err := os.WriteFile(destOS, srcBytes, 0o644); err != nil {
						return err
					}
					return runCmd(ctx, env, "git", []string{"config", "--global", "include.path", destOS}, nil)
				default:
					return fmt.Errorf("unsupported dotfile strategy %q", dCopy.Strategy)
				}
			},
		})
	}

	for _, id := range sel.Repos {
		r, ok := repoByID[id]
		if !ok {
			return nil, fmt.Errorf("unknown repo %q", id)
		}
		destExp, err := config.Expand(r.Dest, vars)
		if err != nil {
			return nil, err
		}
		destOS := osPath(destExp, t.GOOS)
		urlCopy := r.URL
		actions = append(actions, Action{
			ID:    "repo:" + id,
			Needs: []string{"path"},
			Desc:  []string{FormatCommand(t.GOOS, "git", "clone", "--depth", "1", urlCopy, destOS)},
			Do: func(ctx context.Context, env *Env) error {
				if _, err := os.Stat(destOS); err == nil {
					return nil
				}
				if err := os.MkdirAll(filepath.Dir(destOS), 0o755); err != nil {
					return err
				}
				return runCmd(ctx, env, "git", []string{"clone", "--depth", "1", urlCopy, destOS}, nil)
			},
		})
	}

	if len(sel.MCP) > 0 {
		servers := make(map[string]any, len(sel.MCP))
		for _, id := range sel.MCP {
			s, ok := mcpByID[id]
			if !ok {
				return nil, fmt.Errorf("unknown mcp server %q", id)
			}
			spec := m.MCPSpecFor(s, t.GOOS)
			if spec == nil {
				return nil, fmt.Errorf("mcp %q has no spec for %q", id, t.GOOS)
			}
			entry := make(map[string]any)
			if spec.URL != "" {
				u, err := config.Expand(spec.URL, vars)
				if err != nil {
					return nil, err
				}
				entry["url"] = u
			} else {
				cmd, err := expandPathValue(spec.Command, vars, t.GOOS)
				if err != nil {
					return nil, err
				}
				entry["command"] = cmd
				if len(spec.Args) > 0 {
					args := make([]string, len(spec.Args))
					for i, a := range spec.Args {
						ea, err := expandPathValue(a, vars, t.GOOS)
						if err != nil {
							return nil, err
						}
						args[i] = ea
					}
					entry["args"] = args
				}
				if len(spec.Env) > 0 {
					envMap := make(map[string]string, len(spec.Env))
					for k, v := range spec.Env {
						ev, err := expandPathValue(v, vars, t.GOOS)
						if err != nil {
							return nil, err
						}
						envMap[k] = ev
					}
					entry["env"] = envMap
				}
			}
			servers[id] = entry
		}

		mcpPathOS := osPath(vars["HOME"]+"/.gemini/config/mcp_config.json", t.GOOS)
		prettyBytes, err := json.MarshalIndent(map[string]any{"mcpServers": servers}, "", "  ")
		if err != nil {
			return nil, err
		}
		desc := append([]string{"merge into " + mcpPathOS + ":"}, strings.Split(string(prettyBytes), "\n")...)
		actions = append(actions, Action{
			ID:    "mcp:config",
			Needs: []string{"path"},
			Desc:  desc,
			Do: func(ctx context.Context, env *Env) error {
				if err := os.MkdirAll(filepath.Dir(mcpPathOS), 0o755); err != nil {
					return err
				}
				existing, err := os.ReadFile(mcpPathOS)
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				merged, invalid, err := jsonc.MergeMCP(existing, servers)
				if err != nil {
					return err
				}
				if invalid && len(existing) > 0 {
					if err := os.WriteFile(mcpPathOS+".bak", existing, 0o644); err != nil {
						return err
					}
				}
				return os.WriteFile(mcpPathOS, merged, 0o644)
			},
		})
	}

	hasAgy := false
	for _, id := range sel.Tools {
		if id == "agy" {
			hasAgy = true
			break
		}
	}
	if hasAgy {
		pluginDirOS := osPath(vars["HOME"]+"/.gemini/config/plugins/superpowers", t.GOOS)
		actions = append(actions, Action{
			ID:    "agy:superpowers",
			Needs: []string{"path"},
			Desc: []string{
				"agy plugin install superpowers",
				"fallback: " + FormatCommand(t.GOOS, "git", "clone", "https://github.com/obra/superpowers.git", pluginDirOS),
			},
			Do: func(ctx context.Context, env *Env) error {
				if entries, err := os.ReadDir(pluginDirOS); err == nil && len(entries) > 0 {
					return nil
				}
				_ = runCmd(ctx, env, "agy", []string{"plugin", "install", "superpowers"}, nil)
				if entries, err := os.ReadDir(pluginDirOS); err == nil && len(entries) > 0 {
					return nil
				}
				_ = os.RemoveAll(pluginDirOS)
				if err := os.MkdirAll(filepath.Dir(pluginDirOS), 0o755); err != nil {
					return err
				}
				return runCmd(ctx, env, "git", []string{"clone", "https://github.com/obra/superpowers.git", pluginDirOS}, nil)
			},
		})
	}

	return actions, nil
}
