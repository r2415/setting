package installer

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

type mcpStubRunner struct {
	tokenOut string
	tokenErr error
	gotName  string
	gotArgs  []string
	gotOpts  RunOpts
}

func (m *mcpStubRunner) Run(_ context.Context, name string, args []string, opts RunOpts) (string, error) {
	if name == "gh" {
		return m.tokenOut, m.tokenErr
	}
	m.gotName = name
	m.gotArgs = append([]string(nil), args...)
	m.gotOpts = opts
	return "", nil
}

func TestMCPRunInjectsToken(t *testing.T) {
	sr := &mcpStubRunner{tokenOut: "ghp_secret123\n"}
	var in, out, errBuf bytes.Buffer
	err := RunGitHubMCP(context.Background(), sr, `C:\tools\github-mcp-server.exe`, &in, &out, &errBuf)
	if err != nil {
		t.Fatalf("RunGitHubMCP failed: %v", err)
	}
	if sr.gotName != `C:\tools\github-mcp-server.exe` {
		t.Errorf("server = %q", sr.gotName)
	}
	if !slices.Equal(sr.gotArgs, []string{"stdio"}) {
		t.Errorf("args = %v, want [stdio]", sr.gotArgs)
	}
	for _, a := range sr.gotArgs {
		if strings.Contains(a, "ghp_secret123") {
			t.Fatalf("token leaked into args: %v", sr.gotArgs)
		}
	}
	if !slices.Contains(sr.gotOpts.Env, "GITHUB_PERSONAL_ACCESS_TOKEN=ghp_secret123") {
		t.Fatalf("missing GITHUB_PERSONAL_ACCESS_TOKEN in Env")
	}
}

func TestMCPRunNotLoggedIn(t *testing.T) {
	for _, tc := range []mcpStubRunner{
		{tokenOut: "   \n", tokenErr: nil},
		{tokenOut: "", tokenErr: errors.New("exit 1")},
	} {
		sr := tc
		err := RunGitHubMCP(context.Background(), &sr, "srv", nil, nil, nil)
		if err == nil || !strings.Contains(err.Error(), "gh is not logged in; run: gh auth login") {
			t.Fatalf("expected login error, got: %v", err)
		}
	}
}
