// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package diskguard

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"altlinux.space/alt-atomic/selenite/internal/executil"
)

const (
	webContainers = "web_test_1\tweb\ttest\nweb_oneshot_1\tweb\toneshot\nweb_side_1\tweb\tside\n"
	webRunning    = "web_test_1\n"
	goneContainer = "gone_test_1\tgone\ttest\n"
)

func TestEnterEmergencyStopsWorkloads(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)

	e.expectListRunning(t, webRunning) // running workloads
	e.expectHelper(t, []string{"stop-all"}, nil)
	e.expectListRunning(t, "") // verify

	e.sampler.sample = emergencyTestSample
	require.NoError(t, e.g.Tick(t.Context()))

	st := e.loadState(t)
	require.Equal(t, PhaseEmergency, st.Phase)
	require.Equal(t, []string{"web_test_1"}, st.PendingRestart,
		"the container names are the recorded workload IDs")
	require.FileExists(t, e.g.emergencyPath(), "the durable emergency marker must gate the boot")
	require.Equal(t, testNow, st.LastEmergencyAt)
	require.NoFileExists(t, e.g.rebootMarkerPath())
}

func TestEscalationLadderOnDiskFailure(t *testing.T) {
	e := newTestEnv(t)
	e.makeBootGate(t)
	e.syncBallast(t)

	diskErr := errors.New("exec podman-guard-helper: exit status 125: Error: no space left on device")
	e.expectListRunning(t, webRunning)
	for i, command := range []string{"stop-all", "stop-all", "kill-all"} {
		e.runner.EXPECT().Run(mock.Anything, PodmanGuardHelperBin, []string{command}).
			RunAndReturn(func(ctx context.Context, _ string, _ []string, _ ...executil.Option) error {
				requireDeadline(t, ctx, HelperDeadline)
				require.Equal(t, []int{1, 2, 3, 4}[i:], e.g.Ballast.Allocated())
				return diskErr
			}).Once()
	}
	e.expectReboot(t, nil)

	e.sampler.sample = emergencyTestSample
	require.NoError(t, e.g.Tick(t.Context()))

	st := e.loadState(t)
	require.True(t, st.RebootRequested)
	require.FileExists(t, e.g.rebootMarkerPath(), "the reboot needs a durable marker")
	require.Equal(t, []int{4}, e.g.Ballast.Allocated(), "the reserve is kept for recovery")

	e.g.rebootOnce(t.Context(), &st)
	require.FileExists(t, e.g.rebootMarkerPath())
}

func TestEscalationUnrelatedFailureDoesNotEscalate(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)

	otherErr := errors.New("exec podman-guard-helper: fork/exec: no such file or directory")
	e.expectListRunning(t, webRunning)
	e.expectHelper(t, []string{"stop-all"}, otherErr)

	e.sampler.sample = emergencyTestSample
	require.NoError(t, e.g.Tick(t.Context()))

	st := e.loadState(t)
	require.Equal(t, PhaseEmergency, st.Phase, "the emergency is still declared")
	require.False(t, st.RebootRequested, "unrelated failures must not reboot")
	require.Equal(t, []int{1, 2, 3, 4}, e.g.Ballast.Allocated())
}

func TestEscalationRequiresBootGateForReboot(t *testing.T) {
	e := newTestEnv(t) // no boot gate files
	e.syncBallast(t)

	diskErr := errors.New("no space left on device")
	e.expectListRunning(t, webRunning)
	e.expectHelper(t, []string{"stop-all"}, diskErr)
	e.expectHelper(t, []string{"stop-all"}, diskErr)
	e.expectHelper(t, []string{"kill-all"}, diskErr)

	e.sampler.sample = emergencyTestSample
	require.NoError(t, e.g.Tick(t.Context()))

	st := e.loadState(t)
	require.False(t, st.RebootRequested)
	require.NoFileExists(t, e.g.rebootMarkerPath())
}

func TestRecoveryHysteresis(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	require.NoError(t, os.Remove(e.g.Ballast.path(1)))
	require.NoError(t, os.Remove(e.g.Ballast.path(2)))

	e.setState(t, State{
		Phase:           PhaseEmergency,
		PendingRestart:  []string{"web_test_1"},
		LastEmergencyAt: testNow.Add(-time.Hour),
	})

	for i := range RecoverySamples - 1 {
		require.NoError(t, e.g.Tick(t.Context()), "tick %d", i)
		require.Equal(t, PhaseEmergency, e.loadState(t).Phase,
			"a single good sample must not end the emergency")
	}

	e.expectWebRestart(t, nil)
	require.NoError(t, e.g.Tick(t.Context()))

	st := e.loadState(t)
	require.Equal(t, PhaseNormal, st.Phase)
	require.NoFileExists(t, e.g.emergencyPath())
	require.Equal(t, []int{1, 2, 3, 4}, e.g.Ballast.Allocated(), "the reserves are restored")
	require.Equal(t, testNow, st.LastRecoveryAt)
}

func TestRecoveryStartsOnlyPreviouslyRunningContainers(t *testing.T) {
	e := newTestEnv(t)
	// Older controllers saved stopped containers and failed restarts separately.
	require.NoError(t, writeFileAtomic(e.g.statePath(), []byte(`{
		"emergency": true,
		"stopped_workloads": ["web_test_1", "web_oneshot_1"],
		"pending_restart": ["web_oneshot_1"]
	}`)))
	require.Equal(t, []string{"web_oneshot_1", "web_test_1"}, e.loadState(t).PendingRestart)

	e.tick(t, RecoverySamples-1)
	e.workloads.EXPECT().CheckStorageMounts(mock.Anything).Return(nil).Once()
	e.expectListAll(t, webContainers)
	e.workloads.EXPECT().ConfiguredService("web", "oneshot", "").Return(true, nil).Once()
	e.expectHelper(t, []string{"start", "web_oneshot_1"}, nil)
	e.workloads.EXPECT().ConfiguredService("web", "test", "").Return(true, nil).Once()
	e.expectHelper(t, []string{"start", "web_test_1"}, nil) // no start for web_side_1
	require.NoError(t, e.g.Tick(t.Context()))

	require.Empty(t, e.loadState(t).PendingRestart)
}

func TestRecoverySkipsUnconfiguredAndMissingContainers(t *testing.T) {
	e := newTestEnv(t)
	e.workloads.EXPECT().ConfiguredService("gone", "test", "").Return(false, nil).Once()
	e.setState(t, State{
		Phase:          PhaseEmergency,
		PendingRestart: []string{"gone_test_1", "missing_test_1", "web_test_1"},
	})

	e.tick(t, RecoverySamples-1)
	e.workloads.EXPECT().CheckStorageMounts(mock.Anything).Return(nil).Once()
	e.expectListAll(t, goneContainer+webContainers)
	e.workloads.EXPECT().ConfiguredService("web", "test", "").Return(true, nil).Once()
	e.expectHelper(t, []string{"start", "web_test_1"}, nil)
	require.NoError(t, e.g.Tick(t.Context()))

	require.Empty(t, e.loadState(t).PendingRestart, "skipped containers are not kept pending")
}

func TestRecoveryKeepsPendingOnStartFailure(t *testing.T) {
	e := newTestEnv(t)
	e.setState(t, State{Phase: PhaseEmergency, PendingRestart: []string{"web_test_1"}})

	e.tick(t, RecoverySamples-1)
	e.expectWebRestart(t, errors.New("exec: boom"))
	require.NoError(t, e.g.Tick(t.Context()))

	st := e.loadState(t)
	require.Equal(t, PhaseNormal, st.Phase, "the gates are lifted")
	require.Equal(t, []string{"web_test_1"}, st.PendingRestart, "the restart is preserved")

	e.expectWebRestart(t, nil)
	require.NoError(t, e.g.Tick(t.Context()))
	require.Empty(t, e.loadState(t).PendingRestart)
}

func TestTickWarningIsNotRecovered(t *testing.T) {
	e := newTestEnv(t)
	e.setState(t, State{Phase: PhaseEmergency, PendingRestart: []string{"web_test_1"}})
	e.sampler.sample = warningTestSample

	for range RecoverySamples + 2 {
		e.expectListRunning(t, "")
		require.NoError(t, e.g.Tick(t.Context()))
	}
	require.Equal(t, PhaseEmergency, e.loadState(t).Phase, "warning pressure keeps the gates on")
	require.FileExists(t, e.g.emergencyPath())
}

func TestRecoveryWaitsForDebug(t *testing.T) {
	e := newTestEnv(t)
	endDebug := e.g.BeginDebug(t.Context())
	e.setState(t, State{Phase: PhaseEmergency, PendingRestart: []string{"web_test_1"}})

	e.tick(t, RecoverySamples+2)
	require.Equal(t, PhaseEmergency, e.loadState(t).Phase, "recovery waits for the debug session")

	endDebug()
	e.tick(t, RecoverySamples-1)
	e.expectWebRestart(t, nil)
	require.NoError(t, e.g.Tick(t.Context()))
	require.Equal(t, PhaseNormal, e.loadState(t).Phase)
}

func TestFailedRecoveryKeepsGates(t *testing.T) {
	for _, tc := range []struct {
		name               string
		prepare            func(*testing.T, *testEnv)
		manualErr, tickErr error
	}{
		{"insufficient space", func(_ *testing.T, e *testEnv) {
			e.sampler.sample.AvailBytes = WarningThreshold(healthyTestSample.TotalBytes) + 1000
		}, ErrNoHeadroom, nil},
		{"reserve allocation failed", func(t *testing.T, e *testEnv) {
			require.NoError(t, os.MkdirAll(e.g.Ballast.path(1), 0o750))
		}, syscall.EISDIR, syscall.EISDIR},
		{"warning on recheck", func(_ *testing.T, e *testEnv) {
			e.sampler.queue = []Sample{healthyTestSample, warningTestSample}
		}, ErrPressureRemains, nil},
		{"emergency on recheck", func(_ *testing.T, e *testEnv) {
			e.sampler.queue = []Sample{healthyTestSample, emergencyTestSample}
		}, ErrPressureRemains, nil},
	} {
		for _, mode := range []string{"manual", "automatic"} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				e := newTestEnv(t)
				manual := mode == "manual"
				e.setState(t, State{
					Phase:                 PhaseEmergency,
					ManualReleaseRequired: manual,
					RebootRequested:       true,
					PendingRestart:        []string{"web_test_1"},
				})
				before := e.loadState(t)
				if !manual {
					e.tick(t, RecoverySamples-1)
				}
				tc.prepare(t, e)
				if manual {
					require.ErrorIs(t, e.g.ManualRelease(t.Context()), tc.manualErr)
				} else {
					require.ErrorIs(t, e.g.Tick(t.Context()), tc.tickErr)
				}

				require.Empty(t, e.sampler.queue, "the monitor must perform the recheck")
				require.Equal(t, before, e.loadState(t), "preserve the emergency and restart queue")
				require.FileExists(t, e.g.emergencyPath())
				require.FileExists(t, e.g.rebootMarkerPath())
				if errors.Is(tc.manualErr, ErrNoHeadroom) {
					require.Empty(t, e.g.Ballast.Allocated(), "nothing is restored without headroom")
				}
			})
		}
	}
}

func TestRecurrenceGuardRequiresManualRelease(t *testing.T) {
	e := newTestEnv(t)
	e.setState(t, State{
		Phase:          PhaseNormal,
		LastRecoveryAt: testNow.Add(-time.Minute),
		PendingRestart: []string{"web_side_1"},
	})

	e.expectListRunning(t, webRunning)
	e.expectHelper(t, []string{"stop-all"}, nil)
	e.expectListRunning(t, "")

	e.sampler.sample = emergencyTestSample
	require.NoError(t, e.g.Tick(t.Context()))
	st := e.loadState(t)
	require.True(t, st.ManualReleaseRequired, "a rapid recurrence requires manual release")
	require.Equal(t, []string{"web_side_1", "web_test_1"}, st.PendingRestart, "retain earlier failed restarts")

	e.sampler.sample = healthyTestSample
	e.tick(t, RecoverySamples+2)
	require.Equal(t, PhaseEmergency, e.loadState(t).Phase)
	require.True(t, e.loadState(t).ManualReleaseRequired)
}

func TestManualRelease(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	require.NoError(t, os.Remove(e.g.Ballast.path(1)))
	require.NoError(t, os.Remove(e.g.Ballast.path(2)))

	e.setState(t, State{
		Phase:                 PhaseEmergency,
		ManualReleaseRequired: true,
		RebootRequested:       true,
		PendingRestart:        []string{"web_test_1"},
	})

	e.expectWebRestart(t, nil)
	require.NoError(t, e.g.ManualRelease(t.Context()))

	st := e.loadState(t)
	require.Equal(t, PhaseNormal, st.Phase)
	require.False(t, st.ManualReleaseRequired)
	require.False(t, st.RebootRequested)
	require.NoFileExists(t, e.g.emergencyPath())
	require.NoFileExists(t, e.g.rebootMarkerPath())
	require.Equal(t, []int{1, 2, 3, 4}, e.g.Ballast.Allocated())

	require.ErrorIs(t, e.g.ManualRelease(t.Context()), ErrNotActive)
}

func TestManualReleaseDefersDuringDebug(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	require.NoError(t, os.Remove(e.g.Ballast.path(1)))
	endDebug := e.g.BeginDebug(t.Context())

	e.setState(t, State{
		Phase:                 PhaseEmergency,
		ManualReleaseRequired: true,
		PendingRestart:        []string{"web_test_1"},
	})

	require.ErrorIs(t, e.g.ManualRelease(t.Context()), ErrDebugActive)

	st := e.loadState(t)
	require.Equal(t, PhaseEmergency, st.Phase, "the gates stay on until the recovery completes")
	require.FileExists(t, e.g.emergencyPath())
	require.False(t, st.ManualReleaseRequired, "the block is lifted so the monitor can finish")
	require.Equal(t, []string{"web_test_1"}, st.PendingRestart, "the workload IDs are preserved")
	require.NotContains(t, e.g.Ballast.Allocated(), 1, "nothing is restored during a debug session")

	endDebug()
	e.tick(t, RecoverySamples-1)
	e.expectWebRestart(t, nil)
	require.NoError(t, e.g.Tick(t.Context()))

	require.Equal(t, PhaseNormal, e.loadState(t).Phase)
	require.Contains(t, e.g.Ballast.Allocated(), 1, "the reserves are restored after the debug session")
}

func TestMarkerWithoutStateRequiresManualRelease(t *testing.T) {
	e := newTestEnv(t)
	require.NoError(t, e.g.setEmergencyMarker(true)) // state.json is missing

	e.tick(t, RecoverySamples+2)
	st := e.loadState(t)
	require.Equal(t, PhaseEmergency, st.Phase, "the marker keeps the gates on")
	require.True(t, st.ManualReleaseRequired,
		"only a manual release may lift a marker without state")
	require.FileExists(t, e.g.emergencyPath())

	require.NoError(t, e.g.ManualRelease(t.Context()))
	require.Equal(t, PhaseNormal, e.loadState(t).Phase)
	require.NoFileExists(t, e.g.emergencyPath())
}

func TestManualReleaseRepairsCorruptState(t *testing.T) {
	e := newTestEnv(t)
	require.NoError(t, os.MkdirAll(e.g.StateDir, 0o750))
	require.NoError(t, os.WriteFile(e.g.statePath(), []byte("{corrupt"), 0o600))
	require.NoError(t, e.g.setEmergencyMarker(true))
	require.NoError(t, e.g.setRebootMarker(true))

	require.NoError(t, e.g.ManualRelease(t.Context()))

	backup, err := os.ReadFile(e.g.statePath() + ".corrupt")
	require.NoError(t, err, "the corrupt state is preserved in a backup")
	require.Equal(t, "{corrupt", string(backup))
	require.NoFileExists(t, e.g.emergencyPath())
	require.NoFileExists(t, e.g.rebootMarkerPath())
	require.Equal(t, PhaseNormal, e.loadState(t).Phase)
}

func TestFullDiskRetriesKeepDebugReserve(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	attempts := 0
	err := e.g.retryOnFullDisk(func() error {
		require.Equal(t, []int{1, 2, 3, 4}[attempts:], e.g.Ballast.Allocated())
		attempts++
		return errENOSPC
	})
	require.ErrorIs(t, err, errENOSPC)
	require.Equal(t, 4, attempts)
	require.Equal(t, []int{4}, e.g.Ballast.Allocated())
}

func TestTickWarningHysteresis(t *testing.T) {
	e := newTestEnv(t)

	e.sampler.sample = warningTestSample
	require.NoError(t, e.g.Tick(t.Context()))
	require.Equal(t, PhaseWarning, e.loadState(t).Phase)

	e.sampler.sample = healthyTestSample
	e.tick(t, RecoverySamples-1)
	e.sampler.err = errSample
	require.ErrorIs(t, e.g.Tick(t.Context()), errSample)
	e.sampler.err = nil
	for i := range RecoverySamples - 1 {
		require.NoError(t, e.g.Tick(t.Context()), "tick %d", i)
		require.Equal(t, PhaseWarning, e.loadState(t).Phase,
			"the warning phase needs sustained improvement to end")
	}
	require.NoError(t, e.g.Tick(t.Context()))
	require.Equal(t, PhaseNormal, e.loadState(t).Phase)
}

func TestStartupRestoresReserveAndMarker(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	e.setState(t, State{Phase: PhaseEmergency, RebootRequested: true})
	require.NoError(t, os.Remove(e.g.emergencyPath())) // lost in a crash

	e.expectListRunning(t, "") // verified stop before the reserve is freed

	e.g.startup(t.Context())

	require.FileExists(t, e.g.emergencyPath(), "the boot gate marker is restored")

	require.Equal(t, []int{1, 2, 3}, e.g.Ballast.Allocated())
}

func TestReserveIsKeptWhileWorkloadsRun(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	e.setState(t, State{Phase: PhaseEmergency})

	e.expectListRunning(t, webRunning) // still running

	e.g.BeginDebug(t.Context())()

	require.Equal(t, []int{1, 2, 3, 4}, e.g.Ballast.Allocated(), "the reserve stays allocated")
}

func TestConcurrentOperations(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { _ = e.g.Tick(t.Context()) })
		wg.Go(func() { _ = e.g.ManualRelease(t.Context()) })
		wg.Go(func() { e.g.BeginDebug(t.Context())() })
		wg.Go(func() { _, _ = e.g.Status(40 * giB) })
	}
	wg.Wait()

	require.Zero(t, e.g.debugSessions, "all debug sessions ended")
}

func TestRetryStopAfterTimeout(t *testing.T) {
	e := newTestEnv(t)
	e.sampler.sample = emergencyTestSample
	e.expectListRunning(t, webRunning)
	e.expectHelper(t, []string{"stop-all"}, context.DeadlineExceeded)
	require.NoError(t, e.g.Tick(t.Context()))

	e.expectListRunning(t, webRunning+"gone_test_1\n")
	e.expectHelper(t, []string{"stop-all"}, nil)
	e.expectListRunning(t, "")
	require.NoError(t, e.g.Tick(t.Context()))
	st := e.loadState(t)
	require.Equal(t, []string{"gone_test_1", "web_test_1"}, st.PendingRestart)
	require.False(t, st.RebootRequested)

	e.expectListRunning(t, "")
	require.NoError(t, e.g.Tick(t.Context()))
}

func TestRecoveryRetriesTransientErrors(t *testing.T) {
	e := newTestEnv(t)
	names := []string{"web_oneshot_1", "web_test_1"}
	e.setState(t, State{Phase: PhaseEmergency, PendingRestart: names})
	e.workloads.EXPECT().CheckStorageMounts(mock.Anything).Return(errors.New("mount unavailable")).Once()
	require.ErrorIs(t, e.g.ManualRelease(t.Context()), ErrRestartPending)
	st := e.loadState(t)
	require.Equal(t, PhaseNormal, st.Phase)
	require.Equal(t, names, st.PendingRestart)

	before, err := os.Stat(e.g.statePath())
	require.NoError(t, err)
	e.workloads.EXPECT().CheckStorageMounts(mock.Anything).Return(nil).Times(3)
	e.runner.EXPECT().Run(mock.Anything, PodmanGuardHelperBin, []string{"list-all"}, mock.Anything).
		Return(context.DeadlineExceeded).Once()
	require.NoError(t, e.g.Tick(t.Context()))
	require.Equal(t, names, e.loadState(t).PendingRestart)
	after, err := os.Stat(e.g.statePath())
	require.NoError(t, err)
	require.True(t, os.SameFile(before, after), "an unchanged queue must not be rewritten")

	e.expectListAll(t, webContainers)
	e.workloads.EXPECT().ConfiguredService("web", "oneshot", "").Return(false, errors.New("read error")).Once()
	e.workloads.EXPECT().ConfiguredService("web", "test", "").Return(true, nil).Once()
	e.expectHelper(t, []string{"start", "web_test_1"}, nil)
	require.NoError(t, e.g.Tick(t.Context()))
	require.Equal(t, []string{"web_oneshot_1"}, e.loadState(t).PendingRestart)

	e.expectListAll(t, webContainers)
	e.workloads.EXPECT().ConfiguredService("web", "oneshot", "").Return(true, nil).Once()
	e.expectHelper(t, []string{"start", "web_oneshot_1"}, nil)
	require.NoError(t, e.g.Tick(t.Context()))
	require.Empty(t, e.loadState(t).PendingRestart)
}

func TestFailedManualReleaseStillRequiresOperator(t *testing.T) {
	e := newTestEnv(t)
	e.setState(t, State{Phase: PhaseEmergency, ManualReleaseRequired: true})
	e.sampler.sample = warningTestSample
	require.ErrorIs(t, e.g.ManualRelease(t.Context()), ErrNoHeadroom)
	e.sampler.sample = healthyTestSample
	e.tick(t, RecoverySamples+1)
	require.True(t, e.loadState(t).ManualReleaseRequired)
	require.Equal(t, PhaseEmergency, e.loadState(t).Phase)
	require.NoError(t, e.g.ManualRelease(t.Context()))
	require.False(t, e.loadState(t).ManualReleaseRequired)
}

func TestEmergencyRetriesListingBeforeStopping(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	e.sampler.sample = emergencyTestSample
	e.runner.EXPECT().Run(mock.Anything, PodmanGuardHelperBin, []string{"list-running"}, mock.Anything).
		Return(context.DeadlineExceeded).Once()
	require.ErrorIs(t, e.g.Tick(t.Context()), context.DeadlineExceeded)
	require.Error(t, e.g.Check(OpWorkloadStart))
	require.FileExists(t, e.g.emergencyPath())
	require.Equal(t, []int{1, 2, 3, 4}, e.g.Ballast.Allocated())

	e.expectListRunning(t, webRunning)
	e.runner.EXPECT().Run(mock.Anything, PodmanGuardHelperBin, []string{"stop-all"}).
		RunAndReturn(func(context.Context, string, []string, ...executil.Option) error {
			require.Equal(t, []string{"web_test_1"}, e.loadState(t).PendingRestart)
			return nil
		}).Once()
	e.expectListRunning(t, "")
	require.NoError(t, e.g.Tick(t.Context()))

	e.sampler.sample = healthyTestSample
	e.expectWebRestart(t, nil)
	e.tick(t, RecoverySamples)
	require.NoError(t, e.g.Check(OpWorkloadStart))
}

func TestEmergencyFreesSpaceToListWorkloads(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	e.sampler.sample = emergencyTestSample
	e.runner.EXPECT().Run(mock.Anything, PodmanGuardHelperBin, []string{"list-running"}, mock.Anything).
		Return(errDisk).Once()
	e.expectListRunning(t, webRunning)
	e.expectHelper(t, []string{"stop-all"}, errDisk)
	e.expectHelper(t, []string{"stop-all"}, nil)
	e.expectListRunning(t, "")
	require.NoError(t, e.g.Tick(t.Context()))
	st := e.loadState(t)
	require.Equal(t, []int{3, 4}, e.g.Ballast.Allocated(), "listing and stopping each needed space")
	require.Equal(t, []string{"web_test_1"}, st.PendingRestart)
}

func TestCorruptStateWithoutMarkerStaysBlockedOnFailedRelease(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	e.setState(t, State{Phase: PhaseNormal})
	require.NoError(t, os.WriteFile(e.g.statePath(), []byte("{"), 0o600))
	require.Error(t, e.g.Check(OpWorkloadStart))

	e.sampler.sample = emergencyTestSample
	require.ErrorIs(t, e.g.ManualRelease(t.Context()), ErrNoHeadroom)
	require.Error(t, e.g.Check(OpWorkloadStart))
	require.FileExists(t, e.g.emergencyPath())
	require.True(t, e.loadState(t).ManualReleaseRequired)
	backup, err := os.ReadFile(e.g.statePath() + ".corrupt")
	require.NoError(t, err)
	require.Equal(t, "{", string(backup))

	e.sampler.sample = healthyTestSample
	e.tick(t, RecoverySamples)
	require.Error(t, e.g.Check(OpWorkloadStart))
	require.NoError(t, e.g.ManualRelease(t.Context()))
	require.NoError(t, e.g.Check(OpWorkloadStart))
}

func TestManualReleasePreservesUnreadableState(t *testing.T) {
	e := newTestEnv(t)
	require.NoError(t, os.MkdirAll(e.g.statePath(), 0o750))
	require.ErrorContains(t, e.g.ManualRelease(t.Context()), "load state")
	require.DirExists(t, e.g.statePath())
	require.NoFileExists(t, e.g.statePath()+".corrupt")
	require.Error(t, e.g.Check(OpWorkloadStart))
}

func TestInterruptedReleaseKeepsGateAndRestartQueue(t *testing.T) {
	e := newTestEnv(t)
	names := []string{"web_test_1"}
	e.setState(t, State{Phase: PhaseEmergency, PendingRestart: names})
	// Force marker removal to fail after the restart queue has been saved.
	blocker := filepath.Join(e.g.rebootMarkerPath(), "busy")
	require.NoError(t, os.MkdirAll(blocker, 0o750))
	require.ErrorContains(t, e.g.ManualRelease(t.Context()), "remove reboot marker")
	require.FileExists(t, e.g.emergencyPath())
	require.Error(t, e.g.Check(OpWorkloadStart))
	st := e.loadState(t)
	require.True(t, st.ManualReleaseRequired)
	require.Equal(t, names, st.PendingRestart)

	require.NoError(t, os.Remove(blocker))
	e.expectWebRestart(t, nil)
	require.NoError(t, e.g.ManualRelease(t.Context()))
	require.NoError(t, e.g.Check(OpWorkloadStart))
	require.Empty(t, e.loadState(t).PendingRestart)
}

func TestRecoveryRepairsIncompleteBallast(t *testing.T) {
	for _, tc := range []struct {
		name   string
		length int64
	}{
		{"empty", 0},
		{"short", 4096},
		{"sparse", 8192},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.g.Ballast.SizeOf = func(uint64) uint64 { return 8192 }
			e.syncBallast(t)
			b := e.g.Ballast
			e.setState(t, State{Phase: PhaseEmergency})
			require.NoError(t, os.Truncate(b.path(4), 4096))
			require.NoError(t, os.Truncate(b.path(4), tc.length))
			require.NoError(t, e.g.Tick(t.Context()))
			total := healthyTestSample.TotalBytes
			remaining, capacity := b.Reserve(total)
			require.Less(t, remaining, capacity)
			need := capacity - remaining
			e.sampler.sample.AvailBytes = WarningThreshold(total) + need - 1
			require.ErrorIs(t, e.g.ManualRelease(t.Context()), ErrNoHeadroom)
			require.FileExists(t, e.g.emergencyPath())
			left, _ := b.Reserve(total)
			require.Equal(t, remaining, left)

			e.sampler.sample.AvailBytes++
			require.NoError(t, e.g.ManualRelease(t.Context()))
			remaining, capacity = b.Reserve(total)
			require.Equal(t, capacity, remaining)
			require.GreaterOrEqual(t, fileBlocks(t, b.path(4))*512, int64(8192))
		})
	}
}

func TestRecoveryWaitsForDebugWithoutWritableMarker(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	e.setState(t, State{Phase: PhaseEmergency})
	// The old debug marker cannot be created here, even as root.
	require.NoError(t, os.Mkdir(filepath.Join(e.g.StateDir, "debug-active"), 0o750))
	e.expectListRunning(t, "")
	endFirst := e.g.BeginDebug(t.Context())
	endLast := e.g.BeginDebug(t.Context())
	before, err := os.Stat(e.g.statePath())
	require.NoError(t, err)
	require.ErrorIs(t, e.g.ManualRelease(t.Context()), ErrDebugActive)
	after, err := os.Stat(e.g.statePath())
	require.NoError(t, err)
	require.True(t, os.SameFile(before, after), "waiting for debug requires no state changes")
	e.tick(t, RecoverySamples)
	require.Equal(t, PhaseEmergency, e.loadState(t).Phase)
	endFirst()
	require.ErrorIs(t, e.g.ManualRelease(t.Context()), ErrDebugActive)
	endLast()
	require.NoError(t, e.g.ManualRelease(t.Context()))
	require.Equal(t, PhaseNormal, e.loadState(t).Phase)
}

func TestEmergencyDoesNotStopBeforeSavingWorkloadNames(t *testing.T) {
	e := newTestEnv(t)
	e.sampler.sample = emergencyTestSample
	require.NoError(t, e.g.setEmergencyMarker(true))
	st := e.loadState(t)
	// Block the atomic rename with a directory at the destination.
	require.NoError(t, os.Mkdir(e.g.statePath(), 0o750))
	e.expectListRunning(t, webRunning)
	require.ErrorContains(t, e.g.stopWorkloads(t.Context(), &st), "save workloads before stop")
	require.Error(t, e.g.Check(OpWorkloadStart))

	require.NoError(t, os.Remove(e.g.statePath()))
	e.expectListRunning(t, webRunning)
	e.expectHelper(t, []string{"stop-all"}, nil)
	e.expectListRunning(t, "")
	require.NoError(t, e.g.Tick(t.Context()))
	require.Equal(t, []string{"web_test_1"}, e.loadState(t).PendingRestart)
}

func TestStartupPreservesFreedSpaceDuringEmergency(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	e.setState(t, State{Phase: PhaseEmergency, ManualReleaseRequired: true})
	// A crash can interrupt the state write after the file was removed.
	path := e.g.Ballast.path(4)
	require.NoError(t, os.Remove(path))
	e.sampler.sample.AvailBytes = WarningThreshold(e.sampler.sample.TotalBytes) + 1
	e.g.startup(t.Context())
	require.NoError(t, e.g.Tick(t.Context()))
	require.NoFileExists(t, path)
	require.ErrorIs(t, e.g.ManualRelease(t.Context()), ErrNoHeadroom)
}

func TestPendingRestartWaitsForWarningRecovery(t *testing.T) {
	e := newTestEnv(t)
	e.setState(t, State{Phase: PhaseWarning, PendingRestart: []string{"web_test_1"}})
	for range RecoverySamples - 1 {
		require.NoError(t, e.g.Tick(t.Context()))
		require.Equal(t, PhaseWarning, e.loadState(t).Phase)
	}
	e.expectWebRestart(t, nil)
	require.NoError(t, e.g.Tick(t.Context()))
	require.Empty(t, e.loadState(t).PendingRestart)
}

func TestStaleDebugMarkerDoesNotBlockRecovery(t *testing.T) {
	e := newTestEnv(t)
	e.setState(t, State{Phase: PhaseEmergency})
	// The PID in an old marker can belong to a different process after reboot.
	path := filepath.Join(e.g.StateDir, "debug-active")
	require.NoError(t, os.WriteFile(path, []byte("pid=1\n"), 0o600))
	require.NoError(t, e.g.ManualRelease(t.Context()))
}

func TestDebugCanUseReserveAfterFailedRecoveryRecheck(t *testing.T) {
	e := newTestEnv(t)
	e.syncBallast(t)
	e.setState(t, State{Phase: PhaseEmergency})
	reserve := e.g.Ballast.path(ballastCount)
	e.expectListRunning(t, "")
	e.g.BeginDebug(t.Context())()
	require.NoFileExists(t, reserve)

	e.sampler.queue = []Sample{healthyTestSample, warningTestSample}
	require.ErrorIs(t, e.g.ManualRelease(t.Context()), ErrPressureRemains)
	require.FileExists(t, reserve)

	e.expectListRunning(t, "")
	e.g.BeginDebug(t.Context())()
	require.NoFileExists(t, reserve)
}
