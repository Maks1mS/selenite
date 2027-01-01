// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package compose

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"altlinux.space/alt-atomic/selenite/internal/diskguard"
	"altlinux.space/alt-atomic/selenite/internal/executil"
)

type runCall struct {
	name string
	args []string
	opts []executil.Option
}

type mockRunner struct {
	calls []runCall
	err   error
}

func (m *mockRunner) Run(_ context.Context, name string, args []string, opts ...executil.Option) error {
	m.calls = append(m.calls, runCall{name: name, args: args, opts: opts})
	return m.err
}

func applyOpts(t *testing.T, opts []executil.Option) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("/bin/true") //nolint:gosec // G204: fixed command in test
	for _, o := range opts {
		o(cmd)
	}
	return cmd
}

func newTestManager(t *testing.T, runner *mockRunner) *Manager {
	t.Helper()
	return &Manager{baseDir: t.TempDir(), runner: runner, guard: &diskguard.Guard{StateDir: t.TempDir()}}
}

func TestDeploy(t *testing.T) {
	t.Run("invalid name", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		err := m.Deploy(context.Background(), "Bad Name", strings.NewReader(""), io.Discard)
		require.Error(t, err)
		require.Empty(t, r.calls)
	})

	t.Run("writes compose.yml and calls up -d", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		content := "services:\n  web:\n    image: nginx\n"
		err := m.Deploy(context.Background(), "mystack", strings.NewReader(content), io.Discard)
		require.NoError(t, err)

		data, err := os.ReadFile(filepath.Join(m.stackPath("mystack"), "compose.yml"))
		require.NoError(t, err)
		require.Equal(t, content, string(data))

		require.Len(t, r.calls, 2)
		require.Equal(t, storageHelperBin, r.calls[0].name)
		require.Equal(t, []string{"check"}, r.calls[0].args)
		require.Equal(t, ExecutorBin, r.calls[1].name)
		require.Equal(t, []string{m.stackPath("mystack"), "up", "-d"}, r.calls[1].args)
	})

	t.Run("runner error is propagated", func(t *testing.T) {
		runErr := errors.New("executor failed")
		r := &mockRunner{err: runErr}
		m := newTestManager(t, r)
		err := m.Deploy(context.Background(), "mystack", strings.NewReader(""), io.Discard)
		require.ErrorIs(t, err, runErr)
	})

	t.Run("storage check failure prevents deploy", func(t *testing.T) {
		r := &mockRunner{err: errors.New("mount not active")}
		m := newTestManager(t, r)
		err := m.Deploy(context.Background(), "mystack", strings.NewReader("x"), io.Discard)
		require.ErrorContains(t, err, "storage")
		require.Len(t, r.calls, 1)
		require.NoFileExists(t, filepath.Join(m.stackPath("mystack"), "compose.yml"))
	})
}

func TestUp(t *testing.T) {
	t.Run("invalid name", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		err := m.Up(context.Background(), "Bad Name", io.Discard)
		require.Error(t, err)
		require.Empty(t, r.calls)
	})

	t.Run("calls up -d", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		err := m.Up(context.Background(), "mystack", io.Discard)
		require.NoError(t, err)
		require.Len(t, r.calls, 2)
		require.Equal(t, storageHelperBin, r.calls[0].name)
		require.Equal(t, []string{"check"}, r.calls[0].args)
		require.Equal(t, ExecutorBin, r.calls[1].name)
		require.Equal(t, []string{m.stackPath("mystack"), "up", "-d"}, r.calls[1].args)
	})

	t.Run("runner error is propagated", func(t *testing.T) {
		runErr := errors.New("executor failed")
		r := &mockRunner{err: runErr}
		m := newTestManager(t, r)
		err := m.Up(context.Background(), "mystack", io.Discard)
		require.ErrorIs(t, err, runErr)
	})
}

func TestRemove(t *testing.T) {
	t.Run("invalid name", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		err := m.Remove(context.Background(), "Bad Name", io.Discard)
		require.Error(t, err)
		require.Empty(t, r.calls)
	})

	t.Run("removes compose.yml and calls down", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)

		stacksDir := filepath.Join(m.baseDir, StacksSubdir)
		require.NoError(t, os.MkdirAll(filepath.Join(stacksDir, "mystack"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(stacksDir, "mystack", "compose.yml"), []byte{}, 0o640)) //gosec:disable G306 -- Expected

		err := m.Remove(context.Background(), "mystack", io.Discard)
		require.NoError(t, err)

		require.Len(t, r.calls, 1)
		require.Equal(t, ExecutorBin, r.calls[0].name)
		require.Equal(t, []string{m.stackPath("mystack"), "down"}, r.calls[0].args)
		require.NoDirExists(t, filepath.Join(stacksDir, "mystack"))
	})
}

func TestDownAndPs(t *testing.T) {
	type opFunc func(m *Manager, stackName string) error

	tests := []struct {
		name     string
		op       opFunc
		wantArgs []string
	}{
		{
			name:     "Down",
			op:       func(m *Manager, s string) error { return m.Down(context.Background(), s, io.Discard) },
			wantArgs: []string{"down"},
		},
		{
			name:     "Ps",
			op:       func(m *Manager, s string) error { return m.Ps(context.Background(), s, io.Discard) },
			wantArgs: []string{"ps"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Run("invalid name", func(t *testing.T) {
				r := &mockRunner{}
				m := newTestManager(t, r)
				err := tt.op(m, "Bad Name")
				require.Error(t, err)
				require.Empty(t, r.calls)
			})

			t.Run("correct calls", func(t *testing.T) {
				r := &mockRunner{}
				m := newTestManager(t, r)
				err := tt.op(m, "mystack")
				require.NoError(t, err)
				require.Len(t, r.calls, 1)
				require.Equal(t, ExecutorBin, r.calls[0].name)
				require.Equal(t, append([]string{m.stackPath("mystack")}, tt.wantArgs...), r.calls[0].args)
			})
		})
	}
}

func TestLogs(t *testing.T) {
	t.Run("invalid name", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		err := m.Logs(context.Background(), "Bad Name", false, "", io.Discard)
		require.Error(t, err)
		require.Empty(t, r.calls)
	})

	tests := []struct {
		name     string
		follow   bool
		service  string
		wantArgs []string
	}{
		{"no follow, no service", false, "", []string{"logs"}},
		{"follow, no service", true, "", []string{"logs", "-f"}},
		{"no follow, with service", false, "web", []string{"logs", "web"}},
		{"follow, with service", true, "web", []string{"logs", "-f", "web"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &mockRunner{}
			m := newTestManager(t, r)
			err := m.Logs(context.Background(), "mystack", tt.follow, tt.service, io.Discard)
			require.NoError(t, err)
			require.Len(t, r.calls, 1)
			require.Equal(t, ExecutorBin, r.calls[0].name)
			require.Equal(t, append([]string{m.stackPath("mystack")}, tt.wantArgs...), r.calls[0].args)
		})
	}
}

func TestShow(t *testing.T) {
	t.Run("invalid name", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		err := m.Show("Bad Name", io.Discard)
		require.ErrorContains(t, err, "invalid stack name")
		require.Empty(t, r.calls)
	})

	t.Run("path traversal name is rejected", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		err := m.Show("../../etc", io.Discard)
		require.ErrorContains(t, err, "invalid stack name")
		require.Empty(t, r.calls)
	})

	t.Run("writes saved compose.yml exactly", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		content := "services:\n  web:\n    image: nginx # keep comments\n\n"
		stacksDir := filepath.Join(m.baseDir, StacksSubdir)
		require.NoError(t, os.MkdirAll(filepath.Join(stacksDir, "mystack"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(stacksDir, "mystack", "compose.yml"), []byte(content), 0o640)) //gosec:disable G306 -- Expected

		out := &strings.Builder{}
		err := m.Show("mystack", out)
		require.NoError(t, err)
		require.Equal(t, content, out.String())
		// show never runs Podman
		require.Empty(t, r.calls)
	})

	t.Run("does not add a trailing newline", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		content := "services: {}"
		stacksDir := filepath.Join(m.baseDir, StacksSubdir)
		require.NoError(t, os.MkdirAll(filepath.Join(stacksDir, "mystack"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(stacksDir, "mystack", "compose.yml"), []byte(content), 0o640)) //gosec:disable G306 -- Expected

		out := &strings.Builder{}
		require.NoError(t, m.Show("mystack", out))
		require.Equal(t, content, out.String())
	})

	t.Run("stack does not exist", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		err := m.Show("nosuch", io.Discard)
		require.ErrorContains(t, err, `stack "nosuch" not found`)
		require.Empty(t, r.calls)
	})

	t.Run("write error is propagated", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		stacksDir := filepath.Join(m.baseDir, StacksSubdir)
		require.NoError(t, os.MkdirAll(filepath.Join(stacksDir, "mystack"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(stacksDir, "mystack", "compose.yml"), []byte("x"), 0o640)) //gosec:disable G306 -- Expected

		err := m.Show("mystack", errWriter{})
		require.ErrorContains(t, err, "write compose.yml")
	})
}

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) {
	return 0, errors.New("broken pipe")
}

func TestList(t *testing.T) {
	t.Run("stacks dir does not exist", func(t *testing.T) {
		m := newTestManager(t, &mockRunner{})
		names, err := m.List()
		require.NoError(t, err)
		require.Nil(t, names)
	})

	t.Run("returns only directories", func(t *testing.T) {
		m := newTestManager(t, &mockRunner{})
		stacksDir := filepath.Join(m.baseDir, StacksSubdir)
		require.NoError(t, os.MkdirAll(filepath.Join(stacksDir, "alpha"), 0o750))
		require.NoError(t, os.MkdirAll(filepath.Join(stacksDir, "beta"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(stacksDir, "somefile"), []byte{}, 0o640)) //gosec:disable G306 -- Expected

		names, err := m.List()
		require.NoError(t, err)
		require.ElementsMatch(t, []string{"alpha", "beta"}, names)
	})

	t.Run("empty stacks dir", func(t *testing.T) {
		m := newTestManager(t, &mockRunner{})
		stacksDir := filepath.Join(m.baseDir, StacksSubdir)
		require.NoError(t, os.MkdirAll(stacksDir, 0o750))

		names, err := m.List()
		require.NoError(t, err)
		require.Empty(t, names)
	})
}

func TestExec(t *testing.T) {
	t.Run("invalid stack name", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		err := m.Exec(context.Background(), "Bad Name", "web", []string{"true"}, ExecOptions{})
		require.ErrorContains(t, err, "invalid stack name")
		require.Empty(t, r.calls)
	})

	t.Run("invalid service name", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		err := m.Exec(context.Background(), "mystack", "bad service", []string{"true"}, ExecOptions{})
		require.ErrorContains(t, err, "invalid service name")
		require.Empty(t, r.calls)
	})

	t.Run("missing command", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		err := m.Exec(context.Background(), "mystack", "web", nil, ExecOptions{})
		require.ErrorContains(t, err, "command is required")
		err = m.Exec(context.Background(), "mystack", "web", []string{""}, ExecOptions{})
		require.ErrorContains(t, err, "command is required")
		require.Empty(t, r.calls)
	})

	t.Run("non-terminal runs with -T and keeps command arguments", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		stdin := strings.NewReader("input")
		var stdout, stderr strings.Builder

		err := m.Exec(context.Background(), "mystack", "web",
			[]string{"sh", "-c", "echo hi", "--color=auto"},
			ExecOptions{User: "0:0", Workdir: "/tmp", Stdin: stdin, Stdout: &stdout, Stderr: &stderr})
		require.NoError(t, err)

		require.Len(t, r.calls, 1)
		require.Equal(t, ExecutorBin, r.calls[0].name)
		require.Equal(t,
			[]string{m.stackPath("mystack"), "exec", "-T", "--user=0:0", "--workdir=/tmp", "web", "sh", "-c", "echo hi", "--color=auto"},
			r.calls[0].args)

		cmd := applyOpts(t, r.calls[0].opts)
		require.Equal(t, stdin, cmd.Stdin)
		require.Equal(t, &stdout, cmd.Stdout)
		require.Equal(t, &stderr, cmd.Stderr)
		require.Nil(t, cmd.SysProcAttr)
		require.Empty(t, cmd.Env)
	})

	t.Run("terminal runs with job control and TERM", func(t *testing.T) {
		r := &mockRunner{}
		m := newTestManager(t, r)
		stdin := strings.NewReader("tty")
		var stdout, stderr strings.Builder

		err := m.Exec(context.Background(), "mystack", "web", []string{"sh"},
			ExecOptions{
				Stdin: stdin, Stdout: &stdout, Stderr: &stderr,
				Terminal: true, Term: "xterm-256color",
			})
		require.NoError(t, err)

		require.Len(t, r.calls, 1)
		require.Equal(t,
			[]string{m.stackPath("mystack"), "exec", "web", "sh"},
			r.calls[0].args)

		cmd := applyOpts(t, r.calls[0].opts)
		require.NotNil(t, cmd.SysProcAttr)
		require.True(t, cmd.SysProcAttr.Setsid)
		require.True(t, cmd.SysProcAttr.Setctty)
		require.Contains(t, cmd.Env, "TERM=xterm-256color")
	})

	t.Run("process exit status becomes ExitError", func(t *testing.T) {
		runErr := exec.Command("/bin/sh", "-c", "exit 5").Run() //nolint:gosec // G204: fixed command in test
		require.Error(t, runErr)

		r := &mockRunner{err: fmt.Errorf("exec %s: %w", ExecutorBin, runErr)}
		m := newTestManager(t, r)
		err := m.Exec(context.Background(), "mystack", "web", []string{"false"}, ExecOptions{})
		require.Equal(t, &executil.ExitError{Code: 5}, executil.ExitErrorFrom(err))
		require.ErrorAs(t, err, new(*executil.ExitError))
	})

	t.Run("other errors are wrapped", func(t *testing.T) {
		runErr := errors.New("fork/exec: no such file or directory")
		r := &mockRunner{err: runErr}
		m := newTestManager(t, r)
		err := m.Exec(context.Background(), "mystack", "web", []string{"true"}, ExecOptions{})
		require.ErrorIs(t, err, runErr)
		require.Nil(t, executil.ExitErrorFrom(err))
	})
}

func TestCopy(t *testing.T) {
	for _, args := range [][]string{{"-", "web:/tmp"}, {"web:/tmp/a b:c", "-"}} {
		r := &mockRunner{}
		m := newTestManager(t, r)
		input := strings.NewReader("archive")
		var stdout, stderr strings.Builder
		require.NoError(t, m.Copy(t.Context(), "myapp", args, input, &stdout, &stderr))
		require.Len(t, r.calls, 1)
		call := r.calls[0]
		require.Equal(t, ExecutorBin, call.name)
		require.Equal(t, []string{m.stackPath("myapp"), "cp", args[0], args[1]}, call.args)
		cmd := applyOpts(t, call.opts)
		if args[0] == "-" {
			require.Same(t, input, cmd.Stdin)
		} else {
			require.Nil(t, cmd.Stdin)
		}
		require.Same(t, &stdout, cmd.Stdout)
		require.Same(t, &stderr, cmd.Stderr)
	}
}

func TestCopyRejectsHostPaths(t *testing.T) {
	r := &mockRunner{}
	m := newTestManager(t, r)
	for _, args := range [][]string{
		{"/etc/passwd", "web:/tmp"}, {"web:/tmp", "/tmp/file"}, {"-", "--help:path"}, {"-", "/host:file"},
	} {
		require.Error(t, m.Copy(t.Context(), "myapp", args, nil, nil, nil))
	}
	require.Error(t, m.Copy(t.Context(), "../other", []string{"-", "web:/tmp"}, nil, nil, nil))
	require.Empty(t, r.calls)
}
