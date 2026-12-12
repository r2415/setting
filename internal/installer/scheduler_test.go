package installer

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFormatCommandWindows(t *testing.T) {
	got1 := FormatCommand("windows", "git", "config", "--global", "--replace-all", "credential.helper", "")
	want1 := "git config --global --replace-all credential.helper ''"
	if got1 != want1 {
		t.Errorf("got %q, want %q", got1, want1)
	}

	got2 := FormatCommand("windows", "git", "config", "--global", "--add", "credential.helper", "cache --timeout=14400")
	want2 := "git config --global --add credential.helper 'cache --timeout=14400'"
	if got2 != want2 {
		t.Errorf("got %q, want %q", got2, want2)
	}

	got3 := FormatCommand("windows", "uv", "venv", "--python", "3.13", `C:\Users\u\work\.venv`)
	want3 := `uv venv --python 3.13 C:\Users\u\work\.venv`
	if got3 != want3 {
		t.Errorf("plain backslash path should stay unquoted: got %q, want %q", got3, want3)
	}
}

func TestFormatCommandKoreanSpacePath(t *testing.T) {
	got := FormatCommand("windows", "code", `C:\Users\교육생-PC10\My Work`)
	want := `code 'C:\Users\교육생-PC10\My Work'`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFormatCommandLinux(t *testing.T) {
	got := FormatCommand("linux", "sh", "-c", "echo 'hi'")
	want := `sh -c 'echo '\''hi'\'''`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestExecuteRespectsNeeds(t *testing.T) {
	var mu sync.Mutex
	var order []string
	record := func(id string) func(context.Context, *Env) error {
		return func(context.Context, *Env) error {
			mu.Lock()
			order = append(order, id)
			mu.Unlock()
			return nil
		}
	}

	actions := []Action{
		{ID: "c", Needs: []string{"b"}, Do: record("c")},
		{ID: "a", Do: record("a")},
		{ID: "b", Needs: []string{"a"}, Do: record("b")},
	}
	res := Execute(context.Background(), actions, &Env{GOOS: "windows"}, 2, nil)
	if len(res.Failed) != 0 || len(res.Skipped) != 0 {
		t.Fatalf("unexpected failures/skips: %+v", res)
	}
	if !slices.Equal(order, []string{"a", "b", "c"}) {
		t.Fatalf("order = %v, want [a b c]", order)
	}
}

func TestExecuteParallelLimit(t *testing.T) {
	var active, peak atomic.Int32
	mk := func(id string) Action {
		return Action{
			ID: id,
			Do: func(context.Context, *Env) error {
				cur := active.Add(1)
				for {
					prev := peak.Load()
					if cur <= prev || peak.CompareAndSwap(prev, cur) {
						break
					}
				}
				time.Sleep(25 * time.Millisecond)
				active.Add(-1)
				return nil
			},
		}
	}
	actions := []Action{mk("1"), mk("2"), mk("3"), mk("4"), mk("5"), mk("6")}
	res := Execute(context.Background(), actions, &Env{GOOS: "windows"}, 2, nil)
	if len(res.Failed) != 0 || len(res.Skipped) != 0 {
		t.Fatalf("unexpected res: %+v", res)
	}
	if p := peak.Load(); p > 2 || p < 2 {
		t.Fatalf("peak concurrent = %d, want 2", p)
	}
}

func TestExecuteFailureSkipsDependents(t *testing.T) {
	actions := []Action{
		{ID: "a", Do: func(context.Context, *Env) error { return errors.New("boom") }},
		{ID: "b", Needs: []string{"a"}, Do: func(context.Context, *Env) error { t.Fatal("b should not run"); return nil }},
		{ID: "c", Needs: []string{"b"}, Do: func(context.Context, *Env) error { t.Fatal("c should not run"); return nil }},
		{ID: "d", Do: func(context.Context, *Env) error { return nil }},
	}

	events := make(chan Event, 16)
	res := Execute(context.Background(), actions, &Env{GOOS: "windows"}, 4, events)

	var seen []Event
	for ev := range events {
		seen = append(seen, ev)
	}
	if !slices.Equal(res.Failed, []string{"a"}) {
		t.Errorf("Failed = %v, want [a]", res.Failed)
	}
	if !slices.Contains(res.Skipped, "b") || !slices.Contains(res.Skipped, "c") || len(res.Skipped) != 2 {
		t.Errorf("Skipped = %v, want [b c]", res.Skipped)
	}
	if len(seen) == 0 {
		t.Errorf("expected events on channel before close")
	}
}

func TestCheckGraphCycle(t *testing.T) {
	cycle := []Action{
		{ID: "a", Needs: []string{"b"}},
		{ID: "b", Needs: []string{"a"}},
	}
	if err := CheckGraph(cycle); err == nil {
		t.Fatal("expected cycle error")
	}

	unknown := []Action{
		{ID: "a", Needs: []string{"missing"}},
	}
	if err := CheckGraph(unknown); err == nil {
		t.Fatal("expected unknown need error")
	}
}
