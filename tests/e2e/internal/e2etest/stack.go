// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build e2e

package e2etest

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TryDeployStack sends composeYAML via stdin to `stack deploy <name>`,
// returning stderr and the error.
func (c *Client) TryDeployStack(name, composeYAML string) (string, error) {
	var buf strings.Builder
	err := c.Exec("stack deploy "+name,
		WithStdin(strings.NewReader(composeYAML)),
		WithStderr(&buf))
	return buf.String(), err
}

// DeployStack deploys a compose stack, failing the test on error.
func (c *Client) DeployStack(t testing.TB, name, composeYAML string) {
	t.Helper()
	out, err := c.TryDeployStack(name, composeYAML)
	require.NoError(t, err, "stack deploy %q (out: %q)", name, out)
}

// WaitStackRunning waits until a container of the stack is up.
func (c *Client) WaitStackRunning(t testing.TB, stackName string) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for {
		out, err := c.TryRun("stack ps "+stackName, nil)
		if err == nil && strings.Contains(out, "Up ") {
			return
		}
		c.MaybeRedial(t, err)
		if time.Now().After(deadline) {
			t.Fatalf("stack %q did not come up in time\nlast output: %s\nlast error: %v", stackName, out, err)
		}
		time.Sleep(2 * time.Second)
	}
}

// WaitStackHealthy waits until a container of the stack reports healthy.
// It fails fast if the container reports unhealthy.
func (c *Client) WaitStackHealthy(t testing.TB, stackName string) {
	t.Helper()
	deadline := time.Now().Add(120 * time.Second)
	for {
		out, err := c.TryRun("stack ps "+stackName, nil)
		if err == nil {
			if strings.Contains(out, "(healthy)") {
				return
			}
			if strings.Contains(out, "(unhealthy)") {
				t.Fatalf("stack %q is unhealthy\nlast output: %s\nstack logs: %s", stackName, out, c.stackLogs(stackName))
			}
		}
		c.MaybeRedial(t, err)
		if time.Now().After(deadline) {
			t.Fatalf("stack %q did not become healthy in time\nlast output: %s\nlast error: %v\nstack logs: %s", stackName, out, err, c.stackLogs(stackName))
		}
		time.Sleep(2 * time.Second)
	}
}

// stackLogs returns `stack logs` output for diagnostics, ignoring errors.
// It waits briefly first so that `tail -f`-based trace output is flushed.
func (c *Client) stackLogs(stackName string) string {
	time.Sleep(5 * time.Second)
	out, _ := c.TryRun("stack logs "+stackName, nil)
	return out
}
