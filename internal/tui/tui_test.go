package tui

import (
	"bytes"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/r2415/setting/internal/config"
	"github.com/r2415/setting/internal/installer"
)

func sampleManifest() *config.Manifest {
	return &config.Manifest{
		Presets: []config.Preset{
			{ID: "ai", Name: "AI / Deep Learning"},
		},
		Extensions: []config.Extension{
			{ID: "ms-python.python", Always: true},
			{ID: "ms-toolsai.jupyter"},
		},
		Python: []config.PythonPkg{
			{Name: "numpy"},
			{Name: "pandas"},
		},
		Tools: []config.Tool{
			{ID: "gh", Always: true},
			{ID: "fzf"},
		},
		MCP: []config.MCPServer{
			{ID: "context7", Always: true},
			{ID: "playwright"},
		},
	}
}

func TestBuildGroupsExcludesAlways(t *testing.T) {
	m := sampleManifest()
	groups := BuildGroups(m, config.Selection{})
	for _, g := range groups {
		if g.Category == "dotfiles" || g.Category == "repos" {
			t.Errorf("empty group %q should be omitted", g.Category)
		}
		for _, it := range g.Items {
			if it.Key == "ms-python.python" || it.Key == "gh" || it.Key == "context7" {
				t.Errorf("always item %q must be excluded", it.Key)
			}
		}
	}
	if len(groups) != 4 {
		t.Fatalf("got %d groups, want 4", len(groups))
	}
}

func TestBuildGroupsPreselects(t *testing.T) {
	m := sampleManifest()
	defaults := config.Selection{
		Python: []string{"numpy"},
		Tools:  []string{"fzf"},
	}
	groups := BuildGroups(m, defaults)
	selected := map[string]bool{}
	for _, g := range groups {
		for _, it := range g.Items {
			selected[g.Category+":"+it.Key] = it.Selected
		}
	}
	if !selected["python:numpy"] || selected["python:pandas"] {
		t.Errorf("python preselection wrong: %+v", selected)
	}
	if !selected["tools:fzf"] {
		t.Errorf("tools:fzf should be preselected")
	}
}

func TestProgressViewAfterEvents(t *testing.T) {
	actions := []installer.Action{
		{ID: "tool:gh"},
		{ID: "tool:fzf"},
		{ID: "path"},
	}
	ch := make(chan installer.Event, 4)
	m := NewProgressModel(actions, ch)

	m, _ = m.Update(installer.Event{ID: "tool:gh", Status: installer.Done})
	m, _ = m.Update(installer.Event{ID: "tool:fzf", Status: installer.Failed, Msg: "404"})
	m, _ = m.Update(installer.Event{ID: "path", Status: installer.Skipped})

	view := m.View()
	if !strings.Contains(view, "✓ tool:gh") {
		t.Errorf("View missing '✓ tool:gh':\n%s", view)
	}
	if !strings.Contains(view, "✗ tool:fzf") {
		t.Errorf("View missing '✗ tool:fzf':\n%s", view)
	}
	if !strings.Contains(view, "– path") {
		t.Errorf("View missing '– path':\n%s", view)
	}
}

func TestPipedSelectionFallback(t *testing.T) {
	m := sampleManifest()
	var out bytes.Buffer
	presets, err := selectPresetsFromReader(m, strings.NewReader("ai\n"), &out)
	if err != nil {
		t.Fatalf("selectPresetsFromReader failed: %v", err)
	}
	if len(presets) != 1 || presets[0] != "ai" {
		t.Fatalf("presets = %v, want [ai]", presets)
	}

	groups := BuildGroups(m, config.Selection{Python: []string{"numpy"}})
	sel, err := selectItemsFromReader(groups, strings.NewReader("\n"), &out)
	if err != nil {
		t.Fatalf("selectItemsFromReader failed: %v", err)
	}
	if len(sel.Python) != 1 || sel.Python[0] != "numpy" {
		t.Fatalf("expected default preselection kept, got %+v", sel)
	}
}

func TestProgressCtrlCInterrupts(t *testing.T) {
	ch := make(chan installer.Event)
	m := NewProgressModel([]installer.Action{{ID: "tool:gh"}}, ch)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("expected quit cmd on ctrl+c")
	}
	if !WasInterrupted(updated) {
		t.Fatal("expected WasInterrupted(updated) == true after ctrl+c")
	}
}
