package config

import (
	"errors"
	"fmt"
	"strings"
)

// Validate checks manifest schema rules, references, and OS-specific artifacts for goos.
func (m *Manifest) Validate(goos string) error {
	var errs []error

	if m.Version != 1 {
		errs = append(errs, fmt.Errorf("unsupported manifest version %d (want 1)", m.Version))
	}

	presetIDs := make(map[string]bool, len(m.Presets))
	for _, p := range m.Presets {
		if p.ID == "" {
			errs = append(errs, errors.New("preset has empty id"))
			continue
		}
		if presetIDs[p.ID] {
			errs = append(errs, fmt.Errorf("duplicate preset id %q", p.ID))
		}
		presetIDs[p.ID] = true
	}

	extIDs := collectUniqueIDs("extension", len(m.Extensions), func(i int) string { return m.Extensions[i].ID }, &errs)
	pyIDs := collectUniqueIDs("python package", len(m.Python), func(i int) string { return m.Python[i].Name }, &errs)
	toolIDs := collectUniqueIDs("tool", len(m.Tools), func(i int) string { return m.Tools[i].ID }, &errs)
	dotIDs := collectUniqueIDs("dotfile", len(m.Dotfiles.Items), func(i int) string { return m.Dotfiles.Items[i].ID }, &errs)
	repoIDs := collectUniqueIDs("repo", len(m.Repos), func(i int) string { return m.Repos[i].ID }, &errs)
	mcpIDs := collectUniqueIDs("mcp", len(m.MCP), func(i int) string { return m.MCP[i].ID }, &errs)

	for _, t := range m.Tools {
		art := m.ArtifactFor(t, goos)
		if art == nil {
			errs = append(errs, fmt.Errorf("tool %q has no artifact defined for %q", t.ID, goos))
			continue
		}
		switch art.Type {
		case "zip", "tar.gz":
			if strings.TrimSpace(art.URL) == "" {
				errs = append(errs, fmt.Errorf("tool %q (%s) missing url", t.ID, goos))
			}
			if art.SHA256 == "skip" {
				if t.Version != "latest" {
					errs = append(errs, fmt.Errorf("tool %q (%s): sha256 \"skip\" is only allowed when version is \"latest\" (got %q)", t.ID, goos, t.Version))
				}
			} else if !isHex64(art.SHA256) {
				errs = append(errs, fmt.Errorf("tool %q (%s): invalid sha256 %q (must be 64 hex chars or \"skip\")", t.ID, goos, art.SHA256))
			}
		case "script":
			if strings.TrimSpace(art.URL) == "" {
				errs = append(errs, fmt.Errorf("tool %q (%s) script missing url", t.ID, goos))
			}
		case "system":
		default:
			errs = append(errs, fmt.Errorf("tool %q (%s): invalid artifact type %q (want zip, tar.gz, script, or system)", t.ID, goos, art.Type))
		}
	}

	for _, d := range m.Dotfiles.Items {
		switch d.Strategy {
		case "merge-json", "copy", "git-include":
		default:
			errs = append(errs, fmt.Errorf("dotfile %q: invalid strategy %q", d.ID, d.Strategy))
		}
	}

	for _, s := range m.MCP {
		spec := m.MCPSpecFor(s, goos)
		if spec == nil {
			errs = append(errs, fmt.Errorf("mcp %q has no spec for %q", s.ID, goos))
			continue
		}
		hasCmd := strings.TrimSpace(spec.Command) != ""
		hasURL := strings.TrimSpace(spec.URL) != ""
		if hasCmd == hasURL {
			errs = append(errs, fmt.Errorf("mcp %q (%s): must specify exactly one of command or url", s.ID, goos))
		}
	}

	for _, p := range m.Presets {
		checkPresetRefs(p.ID, "extension", p.Select.Extensions, extIDs, &errs)
		checkPresetRefs(p.ID, "python", p.Select.Python, pyIDs, &errs)
		checkPresetRefs(p.ID, "tool", p.Select.Tools, toolIDs, &errs)
		checkPresetRefs(p.ID, "dotfile", p.Select.Dotfiles, dotIDs, &errs)
		checkPresetRefs(p.ID, "repo", p.Select.Repos, repoIDs, &errs)
		checkPresetRefs(p.ID, "mcp", p.Select.MCP, mcpIDs, &errs)
	}

	return errors.Join(errs...)
}

func collectUniqueIDs(kind string, n int, idAt func(int) string, errs *[]error) map[string]bool {
	seen := make(map[string]bool, n)
	for i := 0; i < n; i++ {
		id := idAt(i)
		if id == "" {
			*errs = append(*errs, fmt.Errorf("%s at index %d has empty id", kind, i))
			continue
		}
		if seen[id] {
			*errs = append(*errs, fmt.Errorf("duplicate %s id %q", kind, id))
		}
		seen[id] = true
	}
	return seen
}

func checkPresetRefs(presetID, kind string, refs []string, valid map[string]bool, errs *[]error) {
	for _, ref := range refs {
		if !valid[ref] {
			*errs = append(*errs, fmt.Errorf("preset %q references unknown %s %q", presetID, kind, ref))
		}
	}
}

func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
