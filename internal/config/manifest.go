package config

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// Manifest is the root declarative provisioning configuration.
type Manifest struct {
	Version    int             `yaml:"version"`
	Settings   Settings        `yaml:"settings"`
	Presets    []Preset        `yaml:"presets"`
	Extensions []Extension     `yaml:"extensions"`
	Python     []PythonPkg     `yaml:"python"`
	Tools      []Tool          `yaml:"tools"`
	Dotfiles   DotfilesSection `yaml:"dotfiles"`
	Repos      []Repo          `yaml:"repos"`
	MCP        []MCPServer     `yaml:"mcp"`
	Secrets    Secrets         `yaml:"secrets"`
}

// Settings defines workspace, Python, and Git defaults.
type Settings struct {
	InstallRoot   string      `yaml:"install_root"`
	Workspace     string      `yaml:"workspace"`
	Venv          string      `yaml:"venv"`
	PythonVersion string      `yaml:"python_version"`
	Git           GitIdentity `yaml:"git"`
}

// GitIdentity holds global Git configuration defaults.
type GitIdentity struct {
	Name          string `yaml:"name"`
	Email         string `yaml:"email"`
	DefaultBranch string `yaml:"default_branch"`
	AutoCRLF      bool   `yaml:"autocrlf"`
}

// Preset groups pre-selected items across categories for a workload.
type Preset struct {
	ID     string    `yaml:"id"`
	Name   string    `yaml:"name"`
	Select Selection `yaml:"select"`
}

// Selection lists item identifiers chosen across all categories.
type Selection struct {
	Extensions []string `yaml:"extensions"`
	Python     []string `yaml:"python"`
	Tools      []string `yaml:"tools"`
	Dotfiles   []string `yaml:"dotfiles"`
	Repos      []string `yaml:"repos"`
	MCP        []string `yaml:"mcp"`
}

// Extension describes a VS Code extension entry.
type Extension struct {
	ID     string `yaml:"id"`
	Always bool   `yaml:"always"`
}

// PythonPkg describes a pip package entry.
type PythonPkg struct {
	Name     string `yaml:"name"`
	IndexURL string `yaml:"index_url"`
	Always   bool   `yaml:"always"`
}

// Tool describes a CLI tool or runtime entry with per-OS artifacts.
type Tool struct {
	ID      string    `yaml:"id"`
	Version string    `yaml:"version"`
	Detect  []string  `yaml:"detect"`
	Always  bool      `yaml:"always"`
	Windows *Artifact `yaml:"windows"`
	Linux   *Artifact `yaml:"linux"`
}

// Artifact describes how to install or detect a tool on a specific OS.
type Artifact struct {
	Type   string `yaml:"type"`
	URL    string `yaml:"url"`
	SHA256 string `yaml:"sha256"`
	Bin    string `yaml:"bin"`
}

// DotfilesSection holds the dotfiles source base and configured items.
type DotfilesSection struct {
	Source string    `yaml:"source"`
	Items  []Dotfile `yaml:"items"`
}

// Dotfile describes a configuration file to merge, copy, or include.
type Dotfile struct {
	ID       string `yaml:"id"`
	Src      string `yaml:"src"`
	Dest     string `yaml:"dest"`
	Strategy string `yaml:"strategy"`
	Always   bool   `yaml:"always"`
}

// Repo describes a Git repository to shallow-clone.
type Repo struct {
	ID     string `yaml:"id"`
	URL    string `yaml:"url"`
	Dest   string `yaml:"dest"`
	Always bool   `yaml:"always"`
}

// MCPServer describes an Antigravity MCP server entry.
type MCPServer struct {
	ID      string   `yaml:"id"`
	Always  bool     `yaml:"always"`
	Server  *MCPSpec `yaml:"server"`
	Windows *MCPSpec `yaml:"windows"`
	Linux   *MCPSpec `yaml:"linux"`
}

// MCPSpec configures either a stdio command or a remote Streamable HTTP URL.
type MCPSpec struct {
	Command string            `yaml:"command"`
	Args    []string          `yaml:"args"`
	Env     map[string]string `yaml:"env"`
	URL     string            `yaml:"url"`
}

// Secrets describes encrypted/plain files fetched from a private repository.
type Secrets struct {
	Repo  string       `yaml:"repo"`
	Files []SecretFile `yaml:"files"`
}

// SecretFile maps a file in the secrets repository to its local destination.
type SecretFile struct {
	Src  string `yaml:"src"`
	Dest string `yaml:"dest"`
	Mode string `yaml:"mode"`
}

// Parse decodes YAML bytes into a Manifest.
func Parse(data []byte) (*Manifest, error) {
	var m Manifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	return &m, nil
}

// ArtifactFor returns the Artifact matching goos, or nil if absent.
func (m *Manifest) ArtifactFor(t Tool, goos string) *Artifact {
	switch goos {
	case "windows":
		return t.Windows
	case "linux":
		return t.Linux
	default:
		return nil
	}
}

// MCPSpecFor returns the OS-specific MCPSpec if present, otherwise Server.
func (m *Manifest) MCPSpecFor(s MCPServer, goos string) *MCPSpec {
	switch goos {
	case "windows":
		if s.Windows != nil {
			return s.Windows
		}
	case "linux":
		if s.Linux != nil {
			return s.Linux
		}
	}
	return s.Server
}
