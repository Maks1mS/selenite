// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package compose

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDiskEmergencyBlocksStartsButAllowsCleanup(t *testing.T) {
	r := &mockRunner{}
	m := newTestManager(t, r)
	require.NoError(t, os.WriteFile(filepath.Join(m.guard.StateDir, "emergency"), nil, 0o600))

	err := m.Deploy(t.Context(), "web", strings.NewReader("services: {}"), io.Discard)
	require.ErrorContains(t, err, "disk pressure emergency")
	require.ErrorContains(t, err, "workload start")
	require.ErrorContains(t, m.Up(t.Context(), "web", io.Discard), "disk pressure emergency")
	require.Empty(t, r.calls)

	require.NoError(t, m.Down(t.Context(), "web", io.Discard))
	require.NoError(t, m.Remove(t.Context(), "web", io.Discard))
	require.NotEmpty(t, r.calls)
}

func TestConfiguredService(t *testing.T) {
	m := &Manager{baseDir: t.TempDir(), runner: &mockRunner{}}
	stackDir := filepath.Join(m.stackPath("web"), "compose.yml")
	require.NoError(t, os.MkdirAll(filepath.Dir(stackDir), 0o750))
	require.NoError(t, os.WriteFile(stackDir, []byte("services:\n  test:\n    image: nginx\n"), 0o600))

	for _, tc := range []struct {
		project, service string
		want             bool
	}{
		{"web", "test", true},
		{"web", "oneshot", false},
		{"gone", "test", false},
		{"Bad Name", "test", false},
		{"web", "", false},
	} {
		got, err := m.ConfiguredService(tc.project, tc.service, "")
		require.NoError(t, err)
		require.Equal(t, tc.want, got, "%s/%s", tc.project, tc.service)
	}

	require.NoError(t, os.WriteFile(stackDir, []byte("services: ["), 0o600))
	_, err := m.ConfiguredService("web", "test", "")
	require.ErrorContains(t, err, "parse compose file")

	require.NoError(t, os.Remove(stackDir))
	require.NoError(t, os.Mkdir(stackDir, 0o750))
	_, err = m.ConfiguredService("web", "test", "")
	require.ErrorContains(t, err, "read compose file")
}

func TestConfiguredServiceUsesManagedWorkingDirectory(t *testing.T) {
	m := &Manager{baseDir: t.TempDir()}
	dir := m.stackPath("alpha")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "compose.yml"),
		[]byte("name: beta\nservices:\n  runner:\n    image: nginx\n"), 0o600))
	configured, err := m.ConfiguredService("beta", "runner", dir)
	require.NoError(t, err)
	require.True(t, configured)

	// A supplied directory must match exactly. Falling back to the project
	// here could match an unrelated stack with the same service name.
	for _, invalid := range []string{
		"/other/stacks/alpha", "alpha", dir + "/../alpha", dir + "/nested", m.stackPath("gone"),
	} {
		configured, err = m.ConfiguredService("alpha", "runner", invalid)
		require.NoError(t, err)
		require.False(t, configured, "unexpected match for %q", invalid)
	}
}
