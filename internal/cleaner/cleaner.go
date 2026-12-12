package cleaner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/r2415/setting/internal/installer"
	"github.com/r2415/setting/internal/jsonc"
	"github.com/r2415/setting/internal/state"
)

func osPath(p, goos string) string {
	if goos == "windows" {
		return strings.ReplaceAll(p, "/", `\`)
	}
	return strings.ReplaceAll(p, `\`, "/")
}

// BuildCleanPlan constructs the --clean action sequence from st and t without touching cacheDir or labkit binary.
func BuildCleanPlan(st state.State, t installer.Target) []installer.Action {
	var actions []installer.Action

	installRootOS := osPath(t.Vars["INSTALL_ROOT"], t.GOOS)
	homeOS := osPath(t.Vars["HOME"], t.GOOS)

	// Clear credentials before removing tools/PATH so git and gh are still available.
	actions = append(actions, installer.Action{
		ID:   "clean:git-cred",
		Desc: []string{installer.FormatCommand(t.GOOS, "git", "credential-cache", "exit")},
		Do: func(ctx context.Context, env *installer.Env) error {
			if env != nil && env.Runner != nil {
				_, _ = env.Runner.Run(ctx, "git", []string{"credential-cache", "exit"}, installer.RunOpts{})
			}
			return nil
		},
	})

	actions = append(actions, installer.Action{
		ID:   "clean:gh-logout",
		Desc: []string{installer.FormatCommand(t.GOOS, "gh", "auth", "logout", "--hostname", "github.com")},
		Do: func(ctx context.Context, env *installer.Env) error {
			if env != nil && env.Runner != nil {
				_, _ = env.Runner.Run(ctx, "gh", []string{"auth", "logout", "--hostname", "github.com"}, installer.RunOpts{})
			}
			return nil
		},
	})

	if len(st.PlacedFiles) > 0 {
		files := append([]string(nil), st.PlacedFiles...)
		var desc []string
		for _, f := range files {
			desc = append(desc, "remove file "+osPath(f, t.GOOS))
		}
		goosCopy := t.GOOS
		actions = append(actions, installer.Action{
			ID:   "clean:files",
			Desc: desc,
			Do: func(context.Context, *installer.Env) error {
				for _, f := range files {
					if err := os.Remove(osPath(f, goosCopy)); err != nil && !errors.Is(err, os.ErrNotExist) {
						return err
					}
				}
				return nil
			},
		})
	}

	credDeps := []string{"clean:git-cred", "clean:gh-logout"}
	toolsDir := osPath(t.Vars["INSTALL_ROOT"]+"/tools", t.GOOS)
	tmpDir := osPath(t.Vars["INSTALL_ROOT"]+"/tmp", t.GOOS)
	actions = append(actions, installer.Action{
		ID:    "clean:dirs",
		Needs: credDeps,
		Desc: []string{
			"remove dir " + toolsDir,
			"remove dir " + tmpDir,
		},
		Do: func(context.Context, *installer.Env) error {
			if err := os.RemoveAll(toolsDir); err != nil {
				return err
			}
			return os.RemoveAll(tmpDir)
		},
	})

	extraPaths := append([]string(nil), st.PathEntries...)
	pathDesc := []string{fmt.Sprintf("remove user PATH entries under %s", installRootOS)}
	for _, p := range extraPaths {
		pathDesc = append(pathDesc, "remove user PATH entry "+p)
	}
	actions = append(actions, installer.Action{
		ID:    "clean:path",
		Needs: append([]string(nil), credDeps...),
		Desc:  pathDesc,
		Do: func(context.Context, *installer.Env) error {
			return installer.RemoveUserPath(installRootOS, extraPaths)
		},
	})

	if len(st.MCPIDs) > 0 {
		mcpPath := osPath(homeOS+"/.gemini/config/mcp_config.json", t.GOOS)
		ids := append([]string(nil), st.MCPIDs...)
		actions = append(actions, installer.Action{
			ID:   "clean:mcp",
			Desc: []string{fmt.Sprintf("remove MCP IDs %v from %s", ids, mcpPath)},
			Do: func(context.Context, *installer.Env) error {
				b, err := os.ReadFile(mcpPath)
				if err != nil {
					if errors.Is(err, os.ErrNotExist) {
						return nil
					}
					return err
				}
				out, err := jsonc.RemoveMCP(b, ids)
				if err != nil {
					return err
				}
				return os.WriteFile(mcpPath, out, 0o644)
			},
		})
	}

	return actions
}
