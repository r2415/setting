package installer

import (
	"context"
	"os"
	"strings"
)

// Check describes a command or directory check for the post-install verification summary.
type Check struct {
	Label string
	Cmd   string
	Args  []string
	Dir   string
}

// Row is a single line in the verification summary table.
type Row struct {
	Tool   string
	Status string
}

// Summarize evaluates checks and returns human-readable status rows.
func Summarize(ctx context.Context, r Runner, checks []Check) []Row {
	rows := make([]Row, 0, len(checks))
	for _, c := range checks {
		if c.Dir != "" {
			if entries, err := os.ReadDir(c.Dir); err == nil && len(entries) > 0 {
				rows = append(rows, Row{Tool: c.Label, Status: "OK (" + c.Dir + ")"})
			} else {
				rows = append(rows, Row{Tool: c.Label, Status: "MISSING"})
			}
			continue
		}
		if r == nil {
			rows = append(rows, Row{Tool: c.Label, Status: "MISSING"})
			continue
		}
		out, err := r.Run(ctx, c.Cmd, c.Args, RunOpts{})
		if err != nil {
			rows = append(rows, Row{Tool: c.Label, Status: "MISSING"})
			continue
		}
		line := strings.TrimSpace(out)
		if idx := strings.IndexAny(line, "\r\n"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			line = "INSTALLED"
		}
		rows = append(rows, Row{Tool: c.Label, Status: line})
	}
	return rows
}
