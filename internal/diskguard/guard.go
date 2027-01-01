// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package diskguard

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"syscall"
	"time"

	"charm.land/log/v2"

	"altlinux.space/alt-atomic/selenite/internal/executil"
)

const (
	DefaultStateDir   = "/var/lib/selenite-controller/diskguard"
	DefaultBallastDir = "/var/lib/selenite-controller/ballast"

	PodmanGuardHelperBin = "/usr/libexec/selenite-controller/podman-guard-helper"
	MachineHelperBin     = "/usr/libexec/selenite-controller/selenite-machine-helper"
	GateBinaryPath       = "/usr/bin/selenite-controller"
	GateDropinPath       = "/usr/lib/systemd/user/podman-restart.service.d/20-selenite-diskguard.conf"
)

type Workloads interface {
	CheckStorageMounts(ctx context.Context) error
	ConfiguredService(project, service, workingDir string) (bool, error)
}

type Guard struct {
	StateDir   string
	Ballast    Ballast
	GateBinary string
	GateDropin string
	Runner     executil.Runner
	Workloads  Workloads
	Sample     func() (Sample, error)
	Now        func() time.Time

	mu            sync.Mutex
	debugSessions int
	recoverStreak int
}

func New() *Guard {
	return &Guard{
		StateDir:   DefaultStateDir,
		Ballast:    Ballast{Dir: DefaultBallastDir},
		GateBinary: GateBinaryPath,
		GateDropin: GateDropinPath,
		Runner:     executil.ExecRunner{},
		Now:        time.Now,
		Sample:     sampleFS,
	}
}

var defaultGuard = New()

func Default() *Guard { return defaultGuard }

// Use Bavail because rootless Podman cannot use blocks reserved for root.
func sampleFS() (Sample, error) {
	const path = "/var"
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return Sample{}, fmt.Errorf("statfs %s: %w", path, err)
	}
	if stat.Bsize < 0 {
		return Sample{}, fmt.Errorf("statfs %s: negative block size %d", path, stat.Bsize)
	}
	bs := uint64(stat.Bsize) //nolint:gosec // Bsize is non-negative at this point
	return Sample{
		TotalBytes:  stat.Blocks * bs,
		AvailBytes:  stat.Bavail * bs,
		TotalInodes: stat.Files,
		FreeInodes:  stat.Ffree,
	}, nil
}

func (g *Guard) Status(total uint64) (Status, error) {
	st, err := g.loadState()
	if err != nil {
		return Status{}, fmt.Errorf("status: %w", err)
	}
	status := Status{Phase: st.Phase, ManualReleaseRequired: st.ManualReleaseRequired}
	if st.Phase == PhaseEmergency {
		status.ReserveRemainingBytes, status.ReserveTotalBytes = g.Ballast.Reserve(total)
	}
	return status, nil
}

// Check blocks writes if the emergency state cannot be read.
func (g *Guard) Check(op Op) error {
	st, err := g.loadState()
	if err != nil {
		return fmt.Errorf("disk guard state is unreadable: %w", err)
	}
	if st.Phase == PhaseEmergency {
		return blockedError(op)
	}
	return nil
}

// BeginDebug defers recovery until the last SSH debug session ends. Sessions
// belong to this controller process and never survive its restart.
func (g *Guard) BeginDebug(ctx context.Context) func() {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.debugSessions++
	st, err := g.loadState()
	if err != nil {
		log.Warn("disk guard: cannot load state for debug", "err", err)
	} else if st.Phase == PhaseEmergency {
		g.releaseReserve(ctx)
	}

	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.debugSessions--
	}
}

func (g *Guard) releaseReserve(ctx context.Context) {
	if !fileExists(g.Ballast.path(ballastCount)) {
		return
	}
	if err := g.verifyStopped(ctx); err != nil {
		log.Warn("disk guard: keeping the debug reserve", "err", err)
		return
	}
	g.Ballast.release(ballastCount)
}

func mergeNames(a, b []string) []string {
	merged := slices.Concat(a, b)
	slices.Sort(merged)
	return slices.Compact(merged)
}
