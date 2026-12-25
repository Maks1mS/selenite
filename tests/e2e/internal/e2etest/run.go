// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build e2e

package e2etest

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

// Option redirects the standard streams of an SSH session.
type Option func(*gossh.Session)

func WithStdin(r io.Reader) Option  { return func(s *gossh.Session) { s.Stdin = r } }
func WithStdout(w io.Writer) Option { return func(s *gossh.Session) { s.Stdout = w } }
func WithStderr(w io.Writer) Option { return func(s *gossh.Session) { s.Stderr = w } }
func WithCombinedOutput(w io.Writer) Option {
	return func(s *gossh.Session) { s.Stdout = w; s.Stderr = w }
}

// Exec runs cmd over SSH with optional stream redirection.
func (c *Client) Exec(cmd string, opts ...Option) error {
	sess, err := c.ssh.NewSession()
	if err != nil {
		return fmt.Errorf("new session: %w", err)
	}
	defer sess.Close()

	for _, o := range opts {
		o(sess)
	}
	if err := sess.Run(cmd); err != nil {
		var ee *gossh.ExitError
		if errors.As(err, &ee) {
			return ee
		}
		return err
	}
	return nil
}

// TryRun runs cmd over SSH with combined output capture and an optional
// stdin.
func (c *Client) TryRun(cmd string, stdin io.Reader) (string, error) {
	var buf strings.Builder
	err := c.Exec(cmd, WithCombinedOutput(&buf), WithStdin(stdin))
	return buf.String(), err
}

// TryRunPTY is TryRun in a PTY session.
func (c *Client) TryRunPTY(cmd string) (string, error) {
	return c.TryRunPTYTerm(cmd, "xterm")
}

func (c *Client) TryRunPTYTerm(cmd, term string) (string, error) {
	sess, err := c.ssh.NewSession()
	if err != nil {
		return "", fmt.Errorf("new session: %w", err)
	}
	defer sess.Close()

	if err := sess.RequestPty(term, 80, 24, gossh.TerminalModes{}); err != nil {
		return "", fmt.Errorf("request pty: %w", err)
	}

	var buf strings.Builder
	sess.Stdout = &buf
	sess.Stderr = &buf

	if err := sess.Run(cmd); err != nil {
		var ee *gossh.ExitError
		if errors.As(err, &ee) {
			return buf.String(), ee
		}
		return buf.String(), err
	}
	return buf.String(), nil
}

// ExpectStreamOutput runs cmd over SSH and waits until its combined output
// contains want, failing the test if this does not happen before timeout.
func (c *Client) ExpectStreamOutput(t testing.TB, cmd, want string, timeout time.Duration) {
	t.Helper()

	errTimeout := errors.New("timeout")

	sess, err := c.ssh.NewSession()
	require.NoError(t, err, "new session")
	defer sess.Close()

	pr, pw := io.Pipe()
	defer pw.Close()
	sess.Stdout = pw
	sess.Stderr = pw
	require.NoError(t, sess.Start(cmd), "start %q", cmd)

	// Unblock reads with the exit status once the command terminates.
	go func() { _ = pw.CloseWithError(sess.Wait()) }()
	// And with errTimeout if it does not terminate in time.
	timer := time.AfterFunc(timeout, func() { _ = pw.CloseWithError(errTimeout) })
	defer timer.Stop()

	var buf strings.Builder
	chunk := make([]byte, 4096)
	for {
		n, err := pr.Read(chunk)
		_, _ = buf.Write(chunk[:n])
		if strings.Contains(buf.String(), want) {
			return
		}
		if err != nil {
			if errors.Is(err, errTimeout) {
				t.Fatalf("no %q in output of %q within %s\noutput so far: %s", want, cmd, timeout, buf.String())
			}
			t.Fatalf("command %q exited before producing %q: %v\noutput so far: %s", cmd, want, err, buf.String())
		}
	}
}

// Run runs cmd over SSH, returning its combined output; it fails the test on
// error.
func (c *Client) Run(t testing.TB, cmd string) string {
	t.Helper()
	return c.RunStdin(t, cmd, nil)
}

// RunStdin is Run with stdin attached.
func (c *Client) RunStdin(t testing.TB, cmd string, stdin io.Reader) string {
	t.Helper()
	out, err := c.TryRun(cmd, stdin)
	require.NoError(t, err, "command %q\noutput: %s", cmd, out)
	return out
}

// PtyText normalizes the CRLF output produced by PTY sessions.
func PtyText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r", ""))
}
