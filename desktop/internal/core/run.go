package core

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

// RunResult is the outcome of a finished command.
type RunResult struct {
	Status int    `json:"status"`
	Out    []byte `json:"-"`
	Err    string `json:"err"`
}

// Run executes exe (resolved via PATH when it has no separator) with stdin closed.
// err is non-nil only when the command could not be started; a non-zero exit is reported in Status.
func Run(exe string, args ...string) (RunResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	res := RunResult{Out: out.Bytes(), Err: errb.String()}
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		res.Status = ee.ExitCode()
	default:
		return res, err
	}
	return res, nil
}

// Git runs `git args...` with git looked up on PATH.
func Git(args ...string) (RunResult, error) { return Run("git", args...) }
