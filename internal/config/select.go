package config

// Defaults returns the union of the given presets' selections, excluding always items,
// deduplicated and ordered according to the manifest catalog.
func (m *Manifest) Defaults(presetIDs []string) Selection {
	presetSet := make(map[string]bool, len(presetIDs))
	for _, id := range presetIDs {
		presetSet[id] = true
	}

	var extWant, pyWant, toolWant, dotWant, repoWant, mcpWant = make(map[string]bool), make(map[string]bool), make(map[string]bool), make(map[string]bool), make(map[string]bool), make(map[string]bool)
	for _, p := range m.Presets {
		if !presetSet[p.ID] {
			continue
		}
		for _, id := range p.Select.Extensions {
			extWant[id] = true
		}
		for _, id := range p.Select.Python {
			pyWant[id] = true
		}
		for _, id := range p.Select.Tools {
			toolWant[id] = true
		}
		for _, id := range p.Select.Dotfiles {
			dotWant[id] = true
		}
		for _, id := range p.Select.Repos {
			repoWant[id] = true
		}
		for _, id := range p.Select.MCP {
			mcpWant[id] = true
		}
	}

	return Selection{
		Extensions: filterCatalog(len(m.Extensions), func(i int) (string, bool) { return m.Extensions[i].ID, m.Extensions[i].Always }, extWant, false),
		Python:     filterCatalog(len(m.Python), func(i int) (string, bool) { return m.Python[i].Name, m.Python[i].Always }, pyWant, false),
		Tools:      filterCatalog(len(m.Tools), func(i int) (string, bool) { return m.Tools[i].ID, m.Tools[i].Always }, toolWant, false),
		Dotfiles:   filterCatalog(len(m.Dotfiles.Items), func(i int) (string, bool) { return m.Dotfiles.Items[i].ID, m.Dotfiles.Items[i].Always }, dotWant, false),
		Repos:      filterCatalog(len(m.Repos), func(i int) (string, bool) { return m.Repos[i].ID, m.Repos[i].Always }, repoWant, false),
		MCP:        filterCatalog(len(m.MCP), func(i int) (string, bool) { return m.MCP[i].ID, m.MCP[i].Always }, mcpWant, false),
	}
}

// Resolve merges sel with all manifest items marked always, deduplicated and in manifest order.
func (m *Manifest) Resolve(sel Selection) Selection {
	return Selection{
		Extensions: filterCatalog(len(m.Extensions), func(i int) (string, bool) { return m.Extensions[i].ID, m.Extensions[i].Always }, toSet(sel.Extensions), true),
		Python:     filterCatalog(len(m.Python), func(i int) (string, bool) { return m.Python[i].Name, m.Python[i].Always }, toSet(sel.Python), true),
		Tools:      filterCatalog(len(m.Tools), func(i int) (string, bool) { return m.Tools[i].ID, m.Tools[i].Always }, toSet(sel.Tools), true),
		Dotfiles:   filterCatalog(len(m.Dotfiles.Items), func(i int) (string, bool) { return m.Dotfiles.Items[i].ID, m.Dotfiles.Items[i].Always }, toSet(sel.Dotfiles), true),
		Repos:      filterCatalog(len(m.Repos), func(i int) (string, bool) { return m.Repos[i].ID, m.Repos[i].Always }, toSet(sel.Repos), true),
		MCP:        filterCatalog(len(m.MCP), func(i int) (string, bool) { return m.MCP[i].ID, m.MCP[i].Always }, toSet(sel.MCP), true),
	}
}

func toSet(items []string) map[string]bool {
	s := make(map[string]bool, len(items))
	for _, it := range items {
		s[it] = true
	}
	return s
}

func filterCatalog(n int, itemAt func(int) (string, bool), chosen map[string]bool, includeAlways bool) []string {
	var out []string
	seen := make(map[string]bool, n)
	for i := 0; i < n; i++ {
		id, always := itemAt(i)
		if seen[id] {
			continue
		}
		if includeAlways {
			if always || chosen[id] {
				seen[id] = true
				out = append(out, id)
			}
		} else {
			if !always && chosen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}
