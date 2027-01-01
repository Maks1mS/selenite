// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package machine

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"altlinux.space/alt-atomic/selenite/internal/diskguard"
	"altlinux.space/alt-atomic/selenite/internal/executil/mocks"
)

func markDiskEmergency(t *testing.T, m *machineManager) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(m.guard.StateDir, "emergency"), nil, 0o600))
}

func TestDiskPressureInfo(t *testing.T) {
	m := newTestMachine(t, mocks.NewMockRunner(t))
	var out strings.Builder
	m.writeDiskInfo(&out, 100, 50)
	require.Contains(t, out.String(), "Disk Pressure:  normal\n")

	markDiskEmergency(t, m)
	out.Reset()
	m.writeDiskInfo(&out, 100, 50)
	require.Contains(t, out.String(), "Disk Pressure:  emergency")
	require.Contains(t, out.String(), "machine recover")

	require.NoError(t, os.WriteFile(filepath.Join(m.guard.StateDir, "state.json"), []byte("{"), 0o600))
	out.Reset()
	m.writeDiskInfo(&out, 100, 50)
	require.Contains(t, out.String(), "Disk Pressure:  unknown")
}

func TestRecover(t *testing.T) {
	m := newTestMachine(t, mocks.NewMockRunner(t))
	g := m.guard
	g.Ballast.SizeOf = func(uint64) uint64 { return 4096 }
	g.Sample = func() (diskguard.Sample, error) {
		return diskguard.Sample{TotalBytes: 40 << 30, AvailBytes: 20 << 30}, nil
	}

	markDiskEmergency(t, m)
	endDebug := g.BeginDebug(t.Context())
	var out strings.Builder
	require.NoError(t, m.Recover(t.Context(), &out))
	require.Contains(t, out.String(), "deferred")
	require.FileExists(t, filepath.Join(g.StateDir, "emergency"))
	endDebug()

	out.Reset()
	require.NoError(t, m.Recover(t.Context(), &out))
	require.Contains(t, out.String(), "Disk pressure released")
	require.NoFileExists(t, filepath.Join(g.StateDir, "emergency"))
	require.NoError(t, g.Check(diskguard.OpWorkloadStart))

	// Without workload checks a queued container must be reported as pending.
	state := []byte(`{"phase":"normal","pending_restart":["web_test_1"]}`)
	require.NoError(t, os.WriteFile(filepath.Join(g.StateDir, "state.json"), state, 0o600))
	out.Reset()
	require.NoError(t, m.Recover(t.Context(), &out))
	require.Contains(t, out.String(), "retry automatically")
	require.NotContains(t, out.String(), "are restarted")
}

func TestDiskEmergencyBlocksSystemUpdates(t *testing.T) {
	runner := mocks.NewMockRunner(t)
	m := newTestMachine(t, runner)
	runner.EXPECT().Run(t.Context(), ExecutorBin, []string{"bootc-upgrade"}, mock.Anything).Return(nil).Once()
	require.NoError(t, m.Upgrade(t.Context(), io.Discard))

	markDiskEmergency(t, m)
	err := m.Upgrade(t.Context(), io.Discard)
	require.ErrorContains(t, err, "disk pressure emergency")
	require.ErrorContains(t, err, "system update")
	require.ErrorContains(t, m.Switch(t.Context(), io.Discard, "some/image"), "disk pressure emergency")
}

func TestDiskEmergencyBlocksConfigChanges(t *testing.T) {
	m := newTestMachine(t, mocks.NewMockRunner(t))
	markDiskEmergency(t, m)
	const cfg = "sysctl:\n  params:\n    net.ipv4.ip_unprivileged_port_start: \"1024\"\n"
	err := m.ApplyConfig(t.Context(), strings.NewReader(cfg), io.Discard)
	require.ErrorContains(t, err, "disk pressure emergency")
	require.ErrorContains(t, err, "config change")
	require.ErrorContains(t, m.ApplyPatch(t.Context(), strings.NewReader(cfg), io.Discard), "disk pressure emergency")

	const network = "network:\n  desired_state:\n    interfaces: []\n"
	require.ErrorContains(t, m.DashboardSetNetwork(t.Context(), strings.NewReader(network), io.Discard), "disk pressure emergency")
}
