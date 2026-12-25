// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package executil

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

type Option func(*exec.Cmd)

func WithStdout(w io.Writer) Option         { return func(c *exec.Cmd) { c.Stdout = w } }
func WithStderr(w io.Writer) Option         { return func(c *exec.Cmd) { c.Stderr = w } }
func WithCombinedOutput(w io.Writer) Option { return func(c *exec.Cmd) { c.Stdout = w; c.Stderr = w } }
func WithStdin(r io.Reader) Option          { return func(c *exec.Cmd) { c.Stdin = r } }
func WithDir(dir string) Option             { return func(c *exec.Cmd) { c.Dir = dir } }
func WithEnv(k, v string) Option {
	return func(c *exec.Cmd) { c.Env = append(c.Environ(), k+"="+v) }
}

// WithJobControl sets stdin as the controlling terminal of a new session.
func WithJobControl() Option {
	return func(c *exec.Cmd) {
		c.SysProcAttr = &syscall.SysProcAttr{
			Setsid:  true,
			Setctty: true,
			Ctty:    0,
		}
		// Cancel the entire process group, including child processes.
		c.Cancel = func() error {
			if c.Process == nil {
				return nil
			}
			if err := syscall.Kill(-c.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
				return fmt.Errorf("kill process group: %w", err)
			}
			return nil
		}
	}
}

type ExitError struct {
	Code int
}

func (e *ExitError) Error() string {
	return "exit status " + strconv.Itoa(e.Code)
}

// ExitErrorFrom maps signal N to exit code 128+N.
func ExitErrorFrom(err error) *ExitError {
	if err == nil {
		return nil
	}
	if exitErr, ok := errors.AsType[*ExitError](err); ok {
		return exitErr
	}
	var cmdErr *exec.ExitError
	if !errors.As(err, &cmdErr) {
		return nil
	}
	if code := cmdErr.ExitCode(); code >= 0 {
		return &ExitError{Code: code}
	}
	if status, ok := cmdErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return &ExitError{Code: 128 + int(status.Signal())}
	}
	return &ExitError{Code: 1}
}

// maxErrorOutput limits how much command output is kept for error messages.
const maxErrorOutput = 32 << 10

type Runner interface {
	Run(ctx context.Context, name string, args []string, opts ...Option) error
}

type ExecRunner struct{}

// Run executes the command. Output streams the caller does not collect are
// captured and attached to the returned error.
func (ExecRunner) Run(ctx context.Context, name string, args []string, opts ...Option) error {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec
	for _, o := range opts {
		o(cmd)
	}
	detachStdin(cmd)

	out := &tailBuffer{max: maxErrorOutput}
	if cmd.Stdout == nil {
		cmd.Stdout = out
	}
	if cmd.Stderr == nil {
		cmd.Stderr = out
	}

	if err := cmd.Run(); err != nil {
		if s := out.String(); s != "" {
			return fmt.Errorf("exec %s: %w: %s", name, err, s)
		}
		return fmt.Errorf("exec %s: %w", name, err)
	}
	return nil
}

// Copy stdin separately so cmd.Wait can return while the SSH channel is still open.
func detachStdin(cmd *exec.Cmd) {
	r := cmd.Stdin
	if r == nil {
		return
	}
	if _, isFile := r.(*os.File); isFile {
		return
	}
	cmd.Stdin = nil
	w, err := cmd.StdinPipe()
	if err != nil {
		cmd.Stdin = r
		return
	}
	go func() {
		_, _ = io.Copy(w, r)
		_ = w.Close()
	}()
}

// tailBuffer keeps the last max bytes of everything written to it, dropping
// the oldest data on overflow. It is safe for concurrent use.
type tailBuffer struct {
	mu        sync.Mutex
	max       int
	buf       []byte
	truncated bool
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.max {
		b.buf = b.buf[len(b.buf)-b.max:]
		b.truncated = true
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := strings.TrimSpace(string(b.buf))
	if b.truncated && s != "" {
		return "... output truncated ...\n" + s
	}
	return s
}
