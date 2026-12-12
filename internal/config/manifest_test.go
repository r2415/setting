package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadTestManifest(t *testing.T) *Manifest {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "valid.yaml"))
	if err != nil {
		t.Fatalf("read testdata: %v", err)
	}
	m, err := Parse(b)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	return m
}

func TestParseValid(t *testing.T) {
	m := loadTestManifest(t)

	if m.Version != 1 {
		t.Fatalf("Version = %d, want 1", m.Version)
	}
	if m.Settings.PythonVersion != "3.13" {
		t.Errorf("PythonVersion = %q, want 3.13", m.Settings.PythonVersion)
	}
	if m.Settings.Git.Name != "r2415" || !m.Settings.Git.AutoCRLF {
		t.Errorf("Git identity = %+v", m.Settings.Git)
	}
	if len(m.Presets) != 2 || m.Presets[0].ID != "ai" {
		t.Errorf("Presets = %+v", m.Presets)
	}
	if len(m.Extensions) != 3 || !m.Extensions[0].Always {
		t.Errorf("Extensions = %+v", m.Extensions)
	}
	if len(m.Python) != 2 || m.Python[1].IndexURL != "https://download.pytorch.org/whl/cpu" {
		t.Errorf("Python = %+v", m.Python)
	}
	if len(m.Tools) != 3 || m.Tools[0].Windows == nil || m.Tools[0].Windows.Bin != "cmd" {
		t.Errorf("Tools = %+v", m.Tools)
	}
	if len(m.Dotfiles.Items) != 1 || m.Dotfiles.Items[0].Strategy != "merge-json" {
		t.Errorf("Dotfiles = %+v", m.Dotfiles)
	}
	if len(m.Repos) != 1 || m.Repos[0].ID != "starter" {
		t.Errorf("Repos = %+v", m.Repos)
	}
	if len(m.MCP) != 2 || m.MCP[0].Server == nil || m.MCP[0].Server.URL != "https://mcp.context7.com/mcp" {
		t.Errorf("MCP = %+v", m.MCP)
	}
	if m.Secrets.Repo != "r2415/secrets" || len(m.Secrets.Files) != 1 {
		t.Errorf("Secrets = %+v", m.Secrets)
	}
	if err := m.Validate("windows"); err != nil {
		t.Errorf("Validate(windows) unexpected error: %v", err)
	}
	if err := m.Validate("linux"); err != nil {
		t.Errorf("Validate(linux) unexpected error: %v", err)
	}
}

func TestValidateUnknownPresetRef(t *testing.T) {
	m := loadTestManifest(t)
	m.Presets[0].Select.Tools = append(m.Presets[0].Select.Tools, "nope")

	err := m.Validate("windows")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	want := `preset "ai" references unknown tool "nope"`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q does not contain %q", err.Error(), want)
	}
}

func TestValidateMissingOSArtifact(t *testing.T) {
	m := loadTestManifest(t)
	m.Tools[2].Linux = nil // ripgrep missing linux

	if err := m.Validate("windows"); err != nil {
		t.Fatalf("Validate(windows) unexpected error: %v", err)
	}
	err := m.Validate("linux")
	if err == nil || !strings.Contains(err.Error(), "ripgrep") {
		t.Fatalf("Validate(linux) = %v, want error mentioning ripgrep", err)
	}
}

func TestValidateDuplicateIDs(t *testing.T) {
	m := loadTestManifest(t)
	m.Tools = append(m.Tools, m.Tools[0])
	m.Presets = append(m.Presets, m.Presets[0])
	m.MCP = append(m.MCP, m.MCP[0])

	err := m.Validate("windows")
	if err == nil {
		t.Fatal("expected duplicate ID errors")
	}
	msg := err.Error()
	for _, want := range []string{"duplicate tool", "duplicate preset", "duplicate mcp"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q missing %q", msg, want)
		}
	}
}

func TestValidateBadSHA(t *testing.T) {
	m := loadTestManifest(t)
	m.Tools[1].Windows.SHA256 = "not-a-sha"
	if err := m.Validate("windows"); err == nil {
		t.Fatal("expected error for invalid sha256")
	}

	// skip is rejected unless version is "latest"
	m.Tools[1].Windows.SHA256 = "skip"
	if err := m.Validate("windows"); err == nil {
		t.Fatal("expected error for sha256=skip when version != latest")
	}

	m.Tools[1].Version = "latest"
	m.Tools[1].Linux.SHA256 = "skip"
	if err := m.Validate("windows"); err != nil {
		t.Fatalf("expected sha256=skip with version=latest to pass, got: %v", err)
	}
}

func TestValidateArtifactType(t *testing.T) {
	m := loadTestManifest(t)
	m.Tools[1].Windows.Type = "msi"
	err := m.Validate("windows")
	if err == nil || !strings.Contains(err.Error(), "msi") {
		t.Fatalf("expected artifact type error mentioning msi, got: %v", err)
	}
}

func TestValidateMCPExactlyOne(t *testing.T) {
	m := loadTestManifest(t)
	// Both command and url set
	m.MCP[0].Server.Command = "echo"
	if err := m.Validate("windows"); err == nil {
		t.Fatal("expected error when both command and url are set")
	}

	// Neither set
	m.MCP[0].Server.Command = ""
	m.MCP[0].Server.URL = ""
	if err := m.Validate("windows"); err == nil {
		t.Fatal("expected error when neither command nor url is set")
	}
}
