// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package diskguard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStateRoundTrip(t *testing.T) {
	g := newTestGuard(t)
	require.NoError(t, g.saveState(State{Phase: PhaseWarning}))

	in := State{
		Phase:                 PhaseEmergency,
		ManualReleaseRequired: true,
		RebootRequested:       true,
		PendingRestart:        []string{"web", "db"},
	}
	require.NoError(t, g.saveState(in))

	out, err := g.loadState()
	require.NoError(t, err)
	in.UpdatedAt = testNow
	require.Equal(t, in, out)

	entries, err := os.ReadDir(g.StateDir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "atomic replacement must leave no temporary files")
	require.Equal(t, "state.json", entries[0].Name())
}

func TestStateMissingFile(t *testing.T) {
	g := newTestGuard(t)

	out, err := g.loadState()
	require.NoError(t, err)
	require.Equal(t, PhaseNormal, out.Phase)
}

func TestStateCorruptFile(t *testing.T) {
	g := newTestGuard(t)
	require.NoError(t, os.MkdirAll(g.StateDir, 0o750))
	require.NoError(t, os.WriteFile(g.statePath(), []byte("{not json"), 0o600))

	_, err := g.loadState()
	require.Error(t, err)
}

func TestMarkersAreAuthoritative(t *testing.T) {
	g := newTestGuard(t)

	require.NoError(t, g.saveState(State{Phase: PhaseNormal}))
	require.NoError(t, g.setEmergencyMarker(true))
	require.NoError(t, g.setRebootMarker(true))

	out, err := g.loadState()
	require.NoError(t, err)
	require.Equal(t, PhaseEmergency, out.Phase, "the emergency marker is authoritative")
	require.True(t, out.RebootRequested, "the reboot marker is authoritative")

	require.NoError(t, g.setEmergencyMarker(false))
	require.NoError(t, g.setRebootMarker(false))

	out, err = g.loadState()
	require.NoError(t, err)
	require.Equal(t, PhaseNormal, out.Phase)
	require.False(t, out.RebootRequested)
}

func TestEmergencyMarkerIsDurable(t *testing.T) {
	g := newTestGuard(t)
	require.NoError(t, g.setEmergencyMarker(true))

	data, err := os.ReadFile(g.emergencyPath())
	require.NoError(t, err)
	require.NotEmpty(t, data)

	info, err := os.Stat(g.emergencyPath())
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o644), info.Mode().Perm(),
		"the boot gate runs as the podman executor user and must be able to read the marker")
}

func TestStateDirLayout(t *testing.T) {
	g := newTestGuard(t)
	require.Equal(t, filepath.Join(g.StateDir, "state.json"), g.statePath())
	require.Equal(t, filepath.Join(g.StateDir, "emergency"), g.emergencyPath())
	require.Equal(t, filepath.Join(g.StateDir, "reboot-requested"), g.rebootMarkerPath())
}
