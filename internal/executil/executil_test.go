// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package executil

import (
	"bytes"
	"context"
	"testing"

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
