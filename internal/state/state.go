package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// State tracks files, MCP IDs, and extra PATH entries placed by labkit for --clean teardown.
type State struct {
	PlacedFiles []string `json:"placed_files"`
	MCPIDs      []string `json:"mcp_ids"`
	PathEntries []string `json:"path_entries"`
}

// Path returns the state file path inside installRoot.
func Path(installRoot string) string {
	return filepath.Join(installRoot, "state.json")
}

// Load reads State from path, returning a zero State when the file does not exist.
func Load(path string) (State, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return State{}, nil
		}
		return State{}, err
	}
	if len(b) == 0 {
		return State{}, nil
	}
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		return State{}, err
	}
	return st, nil
}

// Save writes s atomically to path.
func (s State) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(path, b, 0o644)
}
