// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package sshpty runs commands on SSH pseudo-terminals.
package sshpty

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"

	"charm.land/ssh"

	"altlinux.space/alt-atomic/selenite/internal/executil"
)

var ErrNoTerminal = errors.New("requires an active PTY")

type Terminal struct {
	File *os.File
	Term string

	pty  ssh.Pty
	stop chan struct{}
	once sync.Once
}

// Attach forwards window changes until Close. It returns nil for sessions without a PTY.
func Attach(sess ssh.Session) *Terminal {
	if sess == nil {
		return nil
	}
	pty, winch, ok := sess.Pty()
	if !ok {
		return nil
	}
	t := &Terminal{
		File: pty.Slave,
		Term: pty.Term,
		pty:  pty,
		stop: make(chan struct{}),
	}
	go t.forwardResizes(winch)
	return t
}

// Close stops resize forwarding. The SSH session owns the PTY.
func (t *Terminal) Close() {
	t.once.Do(func() { close(t.stop) })
}

func (t *Terminal) forwardResizes(winch <-chan ssh.Window) {
	for {
		select {
		case <-t.stop:
			return
		case win, ok := <-winch:
			if !ok {
				return
			}
			_ = t.pty.Resize(win.Width, win.Height)
		}
	}
}

// NotifyContext cancels the context on an SSH signal request.
func NotifyContext(ctx context.Context, sess ssh.Session) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	if sess == nil {
		return ctx, cancel
	}
	// Buffered so client signals never block the SSH request loop.
	signals := make(chan ssh.Signal, 1)
	sess.Signals(signals)
	go func() {
		defer sess.Signals(nil)
		for {
			select {
			case <-ctx.Done():
				return
			case <-signals:
				cancel()
			}
		}
	}()
	return ctx, cancel
}

func Run(ctx context.Context, sess ssh.Session, name string, args ...string) error {
	t := Attach(sess)
	if t == nil {
		return ErrNoTerminal
	}
	defer t.Close()

	ctx, cancel := NotifyContext(ctx, sess)
	defer cancel()

	//nolint:gosec // name and args come from the trusted caller
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = appendOrReplace(os.Environ(), "TERM="+t.Term)
	executil.WithJobControl()(cmd)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = t.File, t.File, t.File

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start: %w", err)
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("failed to wait: %w", err)
	}
	return nil
}

func appendOrReplace(env []string, kv string) []string {
	key := strings.SplitN(kv, "=", 2)[0] + "="
	for i, e := range env {
		if strings.HasPrefix(e, key) {
			env[i] = kv
			return env
		}
	}
	return append(env, kv)
}
