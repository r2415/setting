package installer

import (
	"context"
	"fmt"
	"sync"
)

// Status represents the lifecycle state of an Action during Execute.
type Status int

const (
	Pending Status = iota
	Running
	Done
	Failed
	Skipped
)

// Event reports a state transition for a single Action.
type Event struct {
	ID     string
	Status Status
	Msg    string
}

// Result summarizes failed and skipped Action IDs after Execute finishes.
type Result struct {
	Failed  []string
	Skipped []string
}

// CheckGraph verifies all Action IDs are unique, all Needs exist, and no cycle exists.
func CheckGraph(actions []Action) error {
	idx := make(map[string]int, len(actions))
	for i, a := range actions {
		if a.ID == "" {
			return fmt.Errorf("action at index %d has empty ID", i)
		}
		if _, dup := idx[a.ID]; dup {
			return fmt.Errorf("duplicate action ID %q", a.ID)
		}
		idx[a.ID] = i
	}
	for _, a := range actions {
		for _, dep := range a.Needs {
			if _, ok := idx[dep]; !ok {
				return fmt.Errorf("action %q depends on unknown action %q", a.ID, dep)
			}
		}
	}

	// 0 = unvisited, 1 = visiting, 2 = visited
	state := make([]int, len(actions))
	var visit func(int) error
	visit = func(i int) error {
		state[i] = 1
		for _, dep := range actions[i].Needs {
			j := idx[dep]
			if state[j] == 1 {
				return fmt.Errorf("dependency cycle involving %q and %q", actions[i].ID, dep)
			}
			if state[j] == 0 {
				if err := visit(j); err != nil {
					return err
				}
			}
		}
		state[i] = 2
		return nil
	}
	for i := range actions {
		if state[i] == 0 {
			if err := visit(i); err != nil {
				return err
			}
		}
	}
	return nil
}

// Execute runs actions respecting Needs dependencies with at most jobs concurrent workers,
// sending status events (if non-nil) and closing events when finished.
func Execute(ctx context.Context, actions []Action, env *Env, jobs int, events chan<- Event) Result {
	if events != nil {
		defer close(events)
	}
	if jobs <= 0 {
		jobs = 1
	}

	emit := func(id string, st Status, msg string) {
		if events != nil {
			events <- Event{ID: id, Status: st, Msg: msg}
		}
	}

	if err := CheckGraph(actions); err != nil {
		var res Result
		for _, a := range actions {
			emit(a.ID, Failed, err.Error())
			res.Failed = append(res.Failed, a.ID)
		}
		return res
	}

	n := len(actions)
	if n == 0 {
		return Result{}
	}

	status := make([]Status, n)
	idx := make(map[string]int, n)
	for i, a := range actions {
		status[i] = Pending
		idx[a.ID] = i
	}

	type doneMsg struct {
		i   int
		err error
	}
	doneCh := make(chan doneMsg, n)
	var wg sync.WaitGroup
	running := 0

	markSkips := func() {
		changed := true
		for changed {
			changed = false
			for i, a := range actions {
				if status[i] != Pending {
					continue
				}
				for _, dep := range a.Needs {
					ds := status[idx[dep]]
					if ds == Failed || ds == Skipped {
						status[i] = Skipped
						emit(a.ID, Skipped, "skipped because "+dep+" did not succeed")
						changed = true
						break
					}
				}
			}
		}
	}

	allTerminal := func() bool {
		for _, s := range status {
			if s == Pending || s == Running {
				return false
			}
		}
		return true
	}

	launchReady := func() {
		for i, a := range actions {
			if running >= jobs {
				break
			}
			if status[i] != Pending {
				continue
			}
			ready := true
			for _, dep := range a.Needs {
				if status[idx[dep]] != Done {
					ready = false
					break
				}
			}
			if !ready {
				continue
			}
			status[i] = Running
			running++
			emit(a.ID, Running, "")
			wg.Add(1)
			go func(index int, act Action) {
				defer wg.Done()
				var err error
				if act.Do != nil {
					err = act.Do(ctx, env)
				}
				doneCh <- doneMsg{i: index, err: err}
			}(i, a)
		}
	}

	for {
		markSkips()
		launchReady()
		if allTerminal() {
			break
		}
		d := <-doneCh
		running--
		if d.err != nil {
			status[d.i] = Failed
			emit(actions[d.i].ID, Failed, d.err.Error())
		} else {
			status[d.i] = Done
			emit(actions[d.i].ID, Done, "")
		}
	}
	wg.Wait()

	var res Result
	for i, a := range actions {
		switch status[i] {
		case Failed:
			res.Failed = append(res.Failed, a.ID)
		case Skipped:
			res.Skipped = append(res.Skipped, a.ID)
		}
	}
	return res
}
