// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package executil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRunAttachesDiscardedOutput(t *testing.T) {
	err := ExecRunner{}.Run(context.Background(), "/bin/sh", []string{"-c", "echo boom >&2; exit 3"})
	require.ErrorContains(t, err, "exit status 3")
	require.ErrorContains(t, err, "boom")
}

func TestRunWithoutOutputHasNoTrailingSeparator(t *testing.T) {
	err := ExecRunner{}.Run(context.Background(), "/bin/sh", []string{"-c", "exit 1"})
	require.EqualError(t, err, "exec /bin/sh: exit status 1")
}

func TestRunAttachesOnlyUnforwardedOutput(t *testing.T) {
	var buf bytes.Buffer
	err := ExecRunner{}.Run(
		context.Background(),
		"/bin/sh",
		[]string{"-c", "echo out; echo boom >&2; exit 1"},
		WithStdout(&buf),
	)
	require.EqualError(t, err, "exec /bin/sh: exit status 1: boom")
	require.Equal(t, "out\n", buf.String())
}

func TestRunDoesNotDuplicateForwardedOutput(t *testing.T) {
	var buf bytes.Buffer
	err := ExecRunner{}.Run(
		context.Background(),
		"/bin/sh",
		[]string{"-c", "echo out; echo boom >&2; exit 1"},
		WithCombinedOutput(&buf),
	)
	require.EqualError(t, err, "exec /bin/sh: exit status 1")
	require.Equal(t, "out\nboom\n", buf.String())
}

func TestRunSuccess(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, ExecRunner{}.Run(
		context.Background(),
		"/bin/sh",
		[]string{"-c", "echo ok"},
		WithCombinedOutput(&buf),
	))
	require.Equal(t, "ok\n", buf.String())
}

func TestTailBufferKeepsTailOnOverflow(t *testing.T) {
	b := &tailBuffer{max: 10}
	_, err := b.Write([]byte("0123456789abcde"))
	require.NoError(t, err)
	require.Equal(t, "... output truncated ...\n56789abcde", b.String())
}

func TestRunForwardsStdin(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, ExecRunner{}.Run(
		context.Background(),
		"/bin/sh",
		[]string{"-c", "cat"},
		WithStdin(strings.NewReader("data\n")),
		WithCombinedOutput(&buf),
	))
	require.Equal(t, "data\n", buf.String())
}

func TestRunDoesNotHangOnOpenStdin(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()

	done := make(chan error, 1)
	go func() {
		done <- ExecRunner{}.Run(
			context.Background(),
			"/bin/sh",
			[]string{"-c", "exit 0"},
			WithStdin(pr),
		)
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("Run blocked on stdin that stayed open")
	}
}

func TestExitErrorFrom(t *testing.T) {
	t.Run("nil error", func(t *testing.T) {
		require.Nil(t, ExitErrorFrom(nil))
	})

	t.Run("exit status is converted", func(t *testing.T) {
		err := ExecRunner{}.Run(context.Background(), "/bin/sh", []string{"-c", "exit 3"})
		require.Equal(t, &ExitError{Code: 3}, ExitErrorFrom(err))
	})

	t.Run("signal death maps to 128+N", func(t *testing.T) {
		err := ExecRunner{}.Run(context.Background(), "/bin/sh", []string{"-c", "kill -9 $$"})
		require.Equal(t, &ExitError{Code: 137}, ExitErrorFrom(err))
	})

	t.Run("wrapped exit error is found", func(t *testing.T) {
		runErr := ExecRunner{}.Run(context.Background(), "/bin/sh", []string{"-c", "exit 7"})
		require.Equal(t, &ExitError{Code: 7}, ExitErrorFrom(fmt.Errorf("run: %w", runErr)))
	})

	t.Run("already typed error is returned as is", func(t *testing.T) {
		want := &ExitError{Code: 2}
		require.Equal(t, want, ExitErrorFrom(fmt.Errorf("wrapped: %w", want)))
	})

	t.Run("unrelated errors", func(t *testing.T) {
		require.Nil(t, ExitErrorFrom(errors.New("boom")))
		require.Nil(t, ExitErrorFrom(fmt.Errorf("wrapped: %w", errors.New("boom"))))
	})
}

func TestWithJobControl(t *testing.T) {
	cmd := exec.Command("/bin/true") //nolint:gosec // G204: fixed command in test
	WithJobControl()(cmd)
	require.NotNil(t, cmd.SysProcAttr)
	require.True(t, cmd.SysProcAttr.Setsid)
	require.True(t, cmd.SysProcAttr.Setctty)
	require.NotNil(t, cmd.Cancel)
}
