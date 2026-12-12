package tui

import (
	"strings"

	"github.com/r2415/setting/internal/config"
)

// Item represents a toggleable checkbox entry in a category group.
type Item struct {
	Key      string
	Label    string
	Selected bool
}

// Group holds toggleable items for a single manifest category.
type Group struct {
	Title    string
	Category string
	Items    []Item
}

func toSet(items []string) map[string]bool {
	s := make(map[string]bool, len(items))
	for _, id := range items {
		s[id] = true
	}
	return s
}

// BuildGroups constructs ordered non-empty toggleable item groups excluding always-on items.
func BuildGroups(m *config.Manifest, defaults config.Selection) []Group {
	extDef := toSet(defaults.Extensions)
	pyDef := toSet(defaults.Python)
	toolDef := toSet(defaults.Tools)
	dotDef := toSet(defaults.Dotfiles)
	repoDef := toSet(defaults.Repos)
	mcpDef := toSet(defaults.MCP)

	var groups []Group
	addGroup := func(cat, title string, items []Item) {
		if len(items) > 0 {
			groups = append(groups, Group{Title: title, Category: cat, Items: items})
		}
	}

	var exts []Item
	for _, e := range m.Extensions {
		if !e.Always {
			exts = append(exts, Item{Key: e.ID, Label: e.ID, Selected: extDef[e.ID]})
		}
	}
	addGroup("extensions", "VS Code Extensions", exts)

	var pys []Item
	for _, p := range m.Python {
		if !p.Always {
			lbl := p.Name
			if p.IndexURL != "" {
				lbl += " (custom index)"
			}
			pys = append(pys, Item{Key: p.Name, Label: lbl, Selected: pyDef[p.Name]})
		}
	}
	addGroup("python", "Python Packages", pys)

	var tools []Item
	for _, t := range m.Tools {
		if !t.Always {
			lbl := t.ID
			if t.Version != "" {
				lbl += " (" + t.Version + ")"
			}
			tools = append(tools, Item{Key: t.ID, Label: lbl, Selected: toolDef[t.ID]})
		}
	}
	addGroup("tools", "CLI Tools & Runtimes", tools)

	var dots []Item
	for _, d := range m.Dotfiles.Items {
		if !d.Always {
			dots = append(dots, Item{Key: d.ID, Label: d.ID + " -> " + d.Dest, Selected: dotDef[d.ID]})
		}
	}
	addGroup("dotfiles", "Dotfiles & Configs", dots)

	var repos []Item
	for _, r := range m.Repos {
		if !r.Always {
			repos = append(repos, Item{Key: r.ID, Label: r.ID + " (" + r.URL + ")", Selected: repoDef[r.ID]})
		}
	}
	addGroup("repos", "Repositories", repos)

	var mcps []Item
	for _, s := range m.MCP {
		if !s.Always {
			mcps = append(mcps, Item{Key: s.ID, Label: s.ID, Selected: mcpDef[s.ID]})
		}
	}
	addGroup("mcp", "MCP Servers (Antigravity)", mcps)

	return groups
}

// AlwaysSummary formats a short comma-separated summary of always-installed items.
func AlwaysSummary(m *config.Manifest) string {
	var always []string
	for _, t := range m.Tools {
		if t.Always {
			always = append(always, t.ID)
		}
	}
	for _, e := range m.Extensions {
		if e.Always {
			always = append(always, e.ID)
		}
	}
	for _, d := range m.Dotfiles.Items {
		if d.Always {
			always = append(always, d.ID)
		}
	}
	for _, s := range m.MCP {
		if s.Always {
			always = append(always, "mcp:"+s.ID)
		}
	}
	if len(always) == 0 {
		return "none"
	}
	return strings.Join(always, ", ")
}

func selectionFromChosen(chosen map[string][]string) config.Selection {
	return config.Selection{
		Extensions: append([]string(nil), chosen["extensions"]...),
		Python:     append([]string(nil), chosen["python"]...),
		Tools:      append([]string(nil), chosen["tools"]...),
		Dotfiles:   append([]string(nil), chosen["dotfiles"]...),
		Repos:      append([]string(nil), chosen["repos"]...),
		MCP:        append([]string(nil), chosen["mcp"]...),
	}
}
