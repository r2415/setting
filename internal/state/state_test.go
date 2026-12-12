package state

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestStateMissingFile(t *testing.T) {
	st, err := Load(filepath.Join(t.TempDir(), "does-not-exist.json"))
	if err != nil {
		t.Fatalf("expected nil error for missing state file, got: %v", err)
	}
	if len(st.PlacedFiles) != 0 || len(st.MCPIDs) != 0 || len(st.PathEntries) != 0 {
		t.Fatalf("expected zero State, got %+v", st)
	}
}

func TestStateSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := Path(dir)
	want := State{
		PlacedFiles: []string{`C:\Users\u\work\.env`, `C:\Users\u\.ssh\id_ed25519`},
		MCPIDs:      []string{"github", "context7"},
		PathEntries: []string{`C:\Users\u\work\.venv\Scripts`},
	}
	if err := want.Save(p); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
