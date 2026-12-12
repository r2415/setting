package installer

import (
	"bytes"
	"context"
	"io"
	"os/exec"
)

// Action is a single unit of provisioning or cleanup work with dry-run descriptions and dependencies.
type Action struct {
	ID    string
	Needs []string
	Desc  []string
	Do    func(ctx context.Context, env *Env) error
}

// Fetcher downloads a remote URL to a local file path.
type Fetcher interface {
	Fetch(ctx context.Context, url, dst string) error
}

// RunOpts configures working directory, environment, and I/O streams for Runner.Run.
type RunOpts struct {
	Dir    string
	Env    []string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Runner executes external commands.
type Runner interface {
	Run(ctx context.Context, name string, args []string, opts RunOpts) (string, error)
}

// Env provides runtime dependencies to Action.Do functions.
type Env struct {
	Runner  Runner
	Fetcher Fetcher
	GOOS    string
	Log     func(id, msg string)
}

// ExecRunner implements Runner using os/exec.
type ExecRunner struct{}

// Run executes name with args, resolving name via current PATH at call time.
func (ExecRunner) Run(ctx context.Context, name string, args []string, opts RunOpts) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	if len(opts.Env) > 0 {
		cmd.Env = opts.Env
	}
	if opts.Stdin != nil {
		cmd.Stdin = opts.Stdin
	}
	if opts.Stdout != nil || opts.Stderr != nil {
		var outBuf bytes.Buffer
		if opts.Stdout != nil {
			cmd.Stdout = opts.Stdout
		} else {
			cmd.Stdout = &outBuf
		}
		if opts.Stderr != nil {
			cmd.Stderr = opts.Stderr
		} else {
			cmd.Stderr = &outBuf
		}
		err := cmd.Run()
		return outBuf.String(), err
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}
