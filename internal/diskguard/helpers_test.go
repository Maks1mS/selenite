// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package diskguard

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	diskmocks "altlinux.space/alt-atomic/selenite/internal/diskguard/mocks"
	"altlinux.space/alt-atomic/selenite/internal/executil"
	"altlinux.space/alt-atomic/selenite/internal/executil/mocks"
)

var testNow = time.Date(2026, time.December, 25, 12, 0, 0, 0, time.UTC)

var (
	errSample = errors.New("statfs: boom")
	errDisk   = errors.New("exec podman-guard-helper: Error: no space left on device")
	errENOSPC = errors.New("write state: ENOSPC")
	errQuota  = errors.New("disk quota exceeded")
)

var healthyTestSample = Sample{
	TotalBytes:  40 * giB,
	AvailBytes:  20 * giB,
	TotalInodes: 10000,
	FreeInodes:  9000,
}

var emergencyTestSample = Sample{
	TotalBytes:  40 * giB,
	AvailBytes:  1 * giB,
	TotalInodes: 10000,
	FreeInodes:  9000,
}

var warningTestSample = Sample{
	TotalBytes:  40 * giB,
	AvailBytes:  3 * giB,
	TotalInodes: 10000,
	FreeInodes:  9000,
}

type fakeSampler struct {
	sample Sample
	queue  []Sample
	err    error
}

func (f *fakeSampler) get() (Sample, error) {
	if f.err != nil {
		return Sample{}, f.err
	}
	if len(f.queue) > 0 {
		s := f.queue[0]
		f.queue = f.queue[1:]
		return s, nil
	}
	return f.sample, nil
}

type testEnv struct {
	g         *Guard
	runner    *mocks.MockRunner
	sampler   *fakeSampler
	workloads *diskmocks.MockWorkloads
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	runner := mocks.NewMockRunner(t)
	sampler := &fakeSampler{sample: healthyTestSample}
	workloads := diskmocks.NewMockWorkloads(t)

	g := &Guard{
		StateDir:   filepath.Join(dir, "state"),
		Ballast:    Ballast{Dir: filepath.Join(dir, "ballast"), SizeOf: func(uint64) uint64 { return 4096 }},
		GateBinary: filepath.Join(dir, "gate", "selenite-controller"),
		GateDropin: filepath.Join(dir, "gate", "20-selenite-diskguard.conf"),
		Runner:     runner,
		Workloads:  workloads,
		Sample:     sampler.get,
		Now:        func() time.Time { return testNow },
	}

	return &testEnv{g: g, runner: runner, sampler: sampler, workloads: workloads}
}

func newTestGuard(t *testing.T) *Guard {
	t.Helper()
	return newTestEnv(t).g
}

func (e *testEnv) makeBootGate(t *testing.T) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(e.g.GateBinary), 0o750))
	require.NoError(t, os.WriteFile(e.g.GateBinary, []byte("#!/bin/sh\nexit 0\n"), 0o600))
	require.NoError(t, os.WriteFile(e.g.GateDropin, []byte("[Service]\n"), 0o600))
}

func (e *testEnv) expectHelper(t *testing.T, args []string, err error) {
	t.Helper()
	e.runner.EXPECT().
		Run(mock.Anything, PodmanGuardHelperBin, args).
		RunAndReturn(func(ctx context.Context, _ string, _ []string, _ ...executil.Option) error {
			requireDeadline(t, ctx, HelperDeadline)
			if args[0] == "stop-all" {
				deadline, _ := ctx.Deadline()
				require.Greater(t, time.Until(deadline), 10*time.Second, "allow the Podman stop grace period")
			}
			return err
		}).
		Once()
}

func (e *testEnv) expectWebRestart(t *testing.T, err error) {
	t.Helper()
	e.workloads.EXPECT().CheckStorageMounts(mock.Anything).Return(nil).Once()
	e.expectListAll(t, webContainers)
	e.workloads.EXPECT().ConfiguredService("web", "test", "").Return(true, nil).Once()
	e.expectHelper(t, []string{"start", "web_test_1"}, err)
}

func (e *testEnv) tick(t *testing.T, count int) {
	t.Helper()
	for i := range count {
		require.NoError(t, e.g.Tick(t.Context()), "tick %d", i)
	}
}

func (e *testEnv) expectListRunning(t *testing.T, out string) {
	t.Helper()
	e.expectContainerList(t, "list-running", out)
}

func (e *testEnv) expectListAll(t *testing.T, out string) {
	t.Helper()
	e.expectContainerList(t, "list-all", out)
}

func (e *testEnv) expectContainerList(t *testing.T, subcommand, out string) {
	t.Helper()
	e.runner.EXPECT().
		Run(mock.Anything, PodmanGuardHelperBin, []string{subcommand}, mock.Anything).
		RunAndReturn(func(ctx context.Context, _ string, _ []string, opts ...executil.Option) error {
			requireDeadline(t, ctx, ListDeadline)
			cmd := &exec.Cmd{}
			for _, o := range opts {
				o(cmd)
			}
			if cmd.Stdout != nil && out != "" {
				_, writeErr := io.WriteString(cmd.Stdout, out)
				require.NoError(t, writeErr)
			}
			return nil
		}).
		Once()
}

func (e *testEnv) expectReboot(t *testing.T, err error) {
	t.Helper()
	e.runner.EXPECT().
		Run(mock.Anything, MachineHelperBin, []string{"reboot"}).
		RunAndReturn(func(ctx context.Context, _ string, _ []string, _ ...executil.Option) error {
			requireDeadline(t, ctx, RebootDeadline)
			return err
		}).
		Once()
}

func requireDeadline(t *testing.T, ctx context.Context, want time.Duration) {
	t.Helper()
	deadline, ok := ctx.Deadline()
	require.True(t, ok, "helper calls must carry a timeout")
	remaining := time.Until(deadline)
	require.LessOrEqual(t, remaining, want+5*time.Second)
	require.GreaterOrEqual(t, remaining, want-5*time.Second)
}

func (e *testEnv) setState(t *testing.T, st State) {
	t.Helper()
	require.NoError(t, e.g.saveState(st))
	require.NoError(t, e.g.setEmergencyMarker(st.Phase == PhaseEmergency))
	require.NoError(t, e.g.setRebootMarker(st.RebootRequested))
}

func (e *testEnv) loadState(t *testing.T) State {
	t.Helper()
	st, err := e.g.loadState()
	require.NoError(t, err)
	return st
}

func (e *testEnv) syncBallast(t *testing.T) {
	t.Helper()
	require.NoError(t, e.g.Ballast.Restore(healthyTestSample))
}
