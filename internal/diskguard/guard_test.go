// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package diskguard

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestCheckAllowsWithoutEmergency(t *testing.T) {
	e := newTestEnv(t)
	for _, op := range []Op{OpWorkloadStart, OpImageWrite, OpSystemUpdate, OpConfigChange} {
		require.NoError(t, e.g.Check(op))
	}
}

func TestCheckBlocksUnderEmergency(t *testing.T) {
	e := newTestEnv(t)
	e.setState(t, State{Phase: PhaseEmergency})

	for _, op := range []Op{OpWorkloadStart, OpImageWrite, OpSystemUpdate, OpConfigChange} {
		err := e.g.Check(op)
		require.Error(t, err, "op %s", op)
		require.ErrorContains(t, err, string(op))
		require.ErrorContains(t, err, "machine recover")
	}
}

func TestCheckBlocksWhenMarkerPresentWithoutState(t *testing.T) {
	e := newTestEnv(t)
	require.NoError(t, e.g.setEmergencyMarker(true))

	require.Error(t, e.g.Check(OpWorkloadStart))
}

func TestCheckFailsClosedOnCorruptState(t *testing.T) {
	e := newTestEnv(t)
	require.NoError(t, os.MkdirAll(e.g.StateDir, 0o750))
	require.NoError(t, os.WriteFile(e.g.statePath(), []byte("{corrupt"), 0o600))

	err := e.g.Check(OpWorkloadStart)
	require.Error(t, err)
	require.ErrorContains(t, err, "unreadable")
}

func TestStatusReserve(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	require.NoError(t, os.Remove(e.g.Ballast.path(4)))
	e.setState(t, State{Phase: PhaseEmergency})
	e.sampler.sample = emergencyTestSample

	status, err := e.g.Status(e.sampler.sample.TotalBytes)
	require.NoError(t, err)
	require.Equal(t, PhaseEmergency, status.Phase)
	require.Equal(t, uint64(3*4096), status.ReserveRemainingBytes)
	require.Equal(t, uint64(4*4096), status.ReserveTotalBytes)
}

func TestReleaseReserveKeptDuringNormalOperation(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)

	e.g.BeginDebug(t.Context())()
	require.Equal(t, []int{1, 2, 3, 4}, e.g.Ballast.Allocated())
}

func TestReleaseReserveFreedUnderEmergency(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	e.setState(t, State{Phase: PhaseEmergency})

	e.expectListRunning(t, "") // verified stop

	e.g.BeginDebug(t.Context())()
	require.Equal(t, []int{1, 2, 3}, e.g.Ballast.Allocated())

	e.g.BeginDebug(t.Context())()
	require.Equal(t, []int{1, 2, 3}, e.g.Ballast.Allocated())
}

func TestRunningContainerNames(t *testing.T) {
	e := newTestEnv(t)
	e.expectListRunning(t, "web_test_1\nweb_oneshot_1\nweb_side_1\n")

	names, err := e.g.runningContainerNames(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"web_oneshot_1", "web_side_1", "web_test_1"}, names,
		"the container names are the recorded workload IDs")
}

func TestRecoveryKeepsQueueWhenChecksAreUnavailable(t *testing.T) {
	e := newTestEnv(t)
	e.g.Workloads = nil
	names := []string{"web_test_1"}
	e.setState(t, State{Phase: PhaseEmergency, PendingRestart: names})
	require.ErrorIs(t, e.g.ManualRelease(t.Context()), ErrRestartPending)
	require.Equal(t, names, e.loadState(t).PendingRestart)
}

func TestIsDiskError(t *testing.T) {
	require.True(t, isDiskError(errDisk))
	require.True(t, isDiskError(errENOSPC))
	require.True(t, isDiskError(errQuota))
	require.False(t, isDiskError(errSample))
	require.False(t, isDiskError(nil))
}

func TestRecoveryUsesComposeWorkingDirectory(t *testing.T) {
	e := newTestEnv(t)
	const dir = "/var/lib/selenite-podman-executor/stacks/alpha"
	e.setState(t, State{Phase: PhaseEmergency, PendingRestart: []string{"beta_runner_1"}})
	e.workloads.EXPECT().CheckStorageMounts(mock.Anything).Return(nil).Once()
	e.expectListAll(t, "beta_runner_1\tbeta\trunner\t"+dir+"\n")
	e.workloads.EXPECT().ConfiguredService("beta", "runner", dir).Return(true, nil).Once()
	e.expectHelper(t, []string{"start", "beta_runner_1"}, nil)
	require.NoError(t, e.g.ManualRelease(t.Context()))
}
