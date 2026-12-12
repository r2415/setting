package tui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/r2415/setting/internal/config"
)

// ErrCancelled is returned when the user aborts an interactive form.
var ErrCancelled = errors.New("cancelled")

var noteStyle = lipgloss.NewStyle().Faint(true)

func isTTY() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// readLine reads a single line byte-by-byte so piped stdin is never over-buffered across prompts.
func readLine(r io.Reader) (string, error) {
	var buf []byte
	var b [1]byte
	for {
		n, err := r.Read(b[:])
		if n > 0 {
			if b[0] == '\n' {
				break
			}
			if b[0] != '\r' {
				buf = append(buf, b[0])
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return string(buf), nil
			}
			return "", err
		}
	}
	return string(buf), nil
}

func mapHuhErr(err error) error {
	if errors.Is(err, huh.ErrUserAborted) {
		return ErrCancelled
	}
	return err
}

// SelectPresets prompts for workload presets.
func SelectPresets(m *config.Manifest) ([]string, error) {
	if !isTTY() {
		return selectPresetsFromReader(m, os.Stdin, os.Stdout)
	}
	if len(m.Presets) == 0 {
		return nil, nil
	}

	var selected []string
	opts := make([]huh.Option[string], 0, len(m.Presets))
	for _, p := range m.Presets {
		opts = append(opts, huh.NewOption(p.Name+" ("+p.ID+")", p.ID))
	}

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title("Step 1/2: Select workload presets").
				Description("Always installed: "+AlwaysSummary(m)).
				Options(opts...).
				Value(&selected),
		),
	)
	if err := form.Run(); err != nil {
		return nil, mapHuhErr(err)
	}
	return selected, nil
}

func selectPresetsFromReader(m *config.Manifest, r io.Reader, w io.Writer) ([]string, error) {
	if len(m.Presets) == 0 {
		return nil, nil
	}
	fmt.Fprintln(w, "Always installed:", AlwaysSummary(m))
	fmt.Fprint(w, "Presets (comma-separated IDs, blank for none): ")
	line, err := readLine(r)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(line)
	if strings.EqualFold(trimmed, "cancel") || strings.EqualFold(trimmed, "q") {
		return nil, ErrCancelled
	}
	if trimmed == "" {
		return nil, nil
	}
	valid := make(map[string]bool, len(m.Presets))
	for _, p := range m.Presets {
		valid[p.ID] = true
	}
	var out []string
	for _, tok := range strings.Split(trimmed, ",") {
		id := strings.TrimSpace(tok)
		if valid[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// SelectItems prompts for per-category granular checkboxes pre-populated from groups.
func SelectItems(m *config.Manifest, groups []Group) (config.Selection, error) {
	if len(groups) == 0 {
		return config.Selection{}, nil
	}
	if !isTTY() {
		return selectItemsFromReader(groups, os.Stdin, os.Stdout)
	}

	ptrs := make(map[string]*[]string, len(groups))
	huhGroups := make([]*huh.Group, 0, len(groups))
	footer := noteStyle.Render("Always installed: " + AlwaysSummary(m))

	for i := range groups {
		g := groups[i]
		var initial []string
		opts := make([]huh.Option[string], 0, len(g.Items))
		for _, it := range g.Items {
			opts = append(opts, huh.NewOption(it.Label, it.Key).Selected(it.Selected))
			if it.Selected {
				initial = append(initial, it.Key)
			}
		}
		vals := initial
		ptrs[g.Category] = &vals
		field := huh.NewMultiSelect[string]().
			Title("Step 2/2: " + g.Title).
			Description(footer).
			Options(opts...).
			Value(&vals)
		huhGroups = append(huhGroups, huh.NewGroup(field))
	}

	form := huh.NewForm(huhGroups...)
	if err := form.Run(); err != nil {
		return config.Selection{}, mapHuhErr(err)
	}

	chosen := make(map[string][]string, len(ptrs))
	for cat, p := range ptrs {
		chosen[cat] = *p
	}
	return selectionFromChosen(chosen), nil
}

func selectItemsFromReader(groups []Group, r io.Reader, w io.Writer) (config.Selection, error) {
	fmt.Fprint(w, "Press Enter to accept preset selections (or 'none'/'cancel'): ")
	line, err := readLine(r)
	if err != nil {
		return config.Selection{}, err
	}
	trimmed := strings.TrimSpace(line)
	if strings.EqualFold(trimmed, "cancel") || strings.EqualFold(trimmed, "q") {
		return config.Selection{}, ErrCancelled
	}

	chosen := make(map[string][]string, len(groups))
	if strings.EqualFold(trimmed, "none") {
		return selectionFromChosen(chosen), nil
	}

	for _, g := range groups {
		for _, it := range g.Items {
			if it.Selected {
				chosen[g.Category] = append(chosen[g.Category], it.Key)
			}
		}
	}
	return selectionFromChosen(chosen), nil
}

// PromptConfirm asks a yes/no confirmation question.
func PromptConfirm(title string) (bool, error) {
	if !isTTY() {
		fmt.Printf("%s [y/N]: ", title)
		line, err := readLine(os.Stdin)
		if err != nil {
			return false, err
		}
		ans := strings.TrimSpace(strings.ToLower(line))
		return ans == "y" || ans == "yes", nil
	}

	var yes bool
	err := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title(title).
				Value(&yes),
		),
	).Run()
	if err != nil {
		return false, mapHuhErr(err)
	}
	return yes, nil
}

// PromptPassphrase asks for a masked secret passphrase.
func PromptPassphrase(title string) (string, error) {
	if !isTTY() {
		fmt.Printf("%s: ", title)
		line, err := readLine(os.Stdin)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(line), nil
	}

	var pass string
	err := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title(title).
				EchoMode(huh.EchoModePassword).
				Value(&pass),
		),
	).Run()
	if err != nil {
		return "", mapHuhErr(err)
	}
	return pass, nil
}
