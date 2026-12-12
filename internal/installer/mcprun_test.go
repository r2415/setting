package installer

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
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

func TestMCPRunReplacesExistingTokenEnv(t *testing.T) {
	t.Setenv("GITHUB_PERSONAL_ACCESS_TOKEN", "stale-token")
	sr := &mcpStubRunner{tokenOut: "fresh-token\n"}
	var in, out, errBuf bytes.Buffer
	if err := RunGitHubMCP(context.Background(), sr, "srv", &in, &out, &errBuf); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, kv := range sr.gotOpts.Env {
		if strings.HasPrefix(kv, "GITHUB_PERSONAL_ACCESS_TOKEN=") {
			count++
			if kv != "GITHUB_PERSONAL_ACCESS_TOKEN=fresh-token" {
				t.Fatalf("unexpected token entry: %q", kv)
			}
		}
	}
	if count != 1 {
		t.Fatalf("expected 1 GITHUB_PERSONAL_ACCESS_TOKEN env entry, got %d", count)
	}
}

func TestMCPRunFallsBackToSiblingGH(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	ghBin := filepath.Join(root, "tools", "gh", "bin", "gh.exe")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(ghBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ghBin, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := resolveGHCommand("windows", filepath.Join(binDir, "labkit.exe"), func(string) (string, error) {
		return "", errors.New("not on PATH")
	})
	if got != ghBin {
		t.Fatalf("resolveGHCommand = %q, want %q", got, ghBin)
	}
}
