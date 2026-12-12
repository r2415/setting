package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/r2415/setting/internal/installer"
)

type eventsClosedMsg struct{}

type progressModel struct {
	order   []string
	status  map[string]installer.Status
	msg     map[string]string
	events  <-chan installer.Event
	spinner spinner.Model
	done    bool
}

var (
	doneStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	failStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	skipStyle = lipgloss.NewStyle().Faint(true)
)

// NewProgressModel builds a Bubble Tea model rendering live per-action status from events.
func NewProgressModel(actions []installer.Action, events <-chan installer.Event) tea.Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	order := make([]string, 0, len(actions))
	st := make(map[string]installer.Status, len(actions))
	for _, a := range actions {
		order = append(order, a.ID)
		st[a.ID] = installer.Pending
	}
	return progressModel{
		order:   order,
		status:  st,
		msg:     make(map[string]string, len(actions)),
		events:  events,
		spinner: sp,
	}
}

func waitEvent(ch <-chan installer.Event) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return eventsClosedMsg{}
		}
		return ev
	}
}

func (m progressModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, waitEvent(m.events))
}

func (m progressModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case installer.Event:
		m.status[msg.ID] = msg.Status
		if msg.Msg != "" {
			m.msg[msg.ID] = msg.Msg
		}
		return m, waitEvent(m.events)
	case eventsClosedMsg:
		m.done = true
		return m, tea.Quit
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m progressModel) View() string {
	var b strings.Builder
	for _, id := range m.order {
		switch m.status[id] {
		case installer.Running:
			fmt.Fprintf(&b, "%s %s\n", m.spinner.View(), id)
		case installer.Done:
			b.WriteString(doneStyle.Render("✓ "+id) + "\n")
		case installer.Failed:
			line := "✗ " + id
			if m.msg[id] != "" {
				line += ": " + m.msg[id]
			}
			b.WriteString(failStyle.Render(line) + "\n")
		case installer.Skipped:
			b.WriteString(skipStyle.Render("– "+id+" (skipped)") + "\n")
		default:
			b.WriteString("  • " + id + "\n")
		}
	}
	return b.String()
}
