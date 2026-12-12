package installer

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
)

// RunGitHubMCP fetches the active GitHub CLI token and execs serverPath in stdio mode
// with GITHUB_PERSONAL_ACCESS_TOKEN injected only into the child environment.
func RunGitHubMCP(ctx context.Context, r Runner, serverPath string, stdin io.Reader, stdout, stderr io.Writer) error {
	if r == nil {
		return errors.New("no command runner configured")
	}
	if strings.TrimSpace(serverPath) == "" {
		return errors.New("missing --server path")
	}

	out, err := r.Run(ctx, "gh", []string{"auth", "token"}, RunOpts{})
	token := strings.TrimSpace(out)
	if err != nil || token == "" {
		return errors.New("gh is not logged in; run: gh auth login")
	}

	env := append(os.Environ(), "GITHUB_PERSONAL_ACCESS_TOKEN="+token)
	_, err = r.Run(ctx, serverPath, []string{"stdio"}, RunOpts{
		Env:    env,
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
	})
	return err
}
