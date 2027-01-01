// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package diskguard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"charm.land/log/v2"

	"altlinux.space/alt-atomic/selenite/internal/executil"
)

const (
	MonitorInterval  = 15 * time.Second
	RecoverySamples  = 4
	RecurrenceWindow = 30 * time.Minute

	// Allow Podman to finish the stop grace period before timing out.
	HelperDeadline = 30 * time.Second
	ListDeadline   = 10 * time.Second
	RebootDeadline = 10 * time.Second
)

var (
	ErrDebugActive     = errors.New("debug session active")
	ErrPressureRemains = errors.New("still under pressure after restoring the reserves")
	ErrNoHeadroom      = errors.New("not enough free space to restore the reserves")
	ErrRestartPending  = errors.New("some containers are waiting to restart")
	ErrNotActive       = errors.New("no active disk emergency")
)

func (g *Guard) Run(ctx context.Context) {
	g.startup(ctx)

	ticker := time.NewTicker(MonitorInterval)
	defer ticker.Stop()
	for {
		if err := g.Tick(ctx); err != nil {
			log.Warn("disk guard: tick", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (g *Guard) startup(ctx context.Context) {
	g.mu.Lock()
	defer g.mu.Unlock()

	st, err := g.loadState()
	if err != nil {
		log.Warn("disk guard: load state", "err", err)
		return
	}
	if st.Phase != PhaseEmergency {
		return
	}
	if err := g.setEmergencyMarker(true); err != nil {
		log.Warn("disk guard: restore emergency marker", "err", err)
	}
	if st.RebootRequested {
		g.releaseReserve(ctx)
	}
}

func (g *Guard) Tick(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	// Only carry the streak forward if this tick confirms a healthy disk.
	previous := g.recoverStreak
	g.recoverStreak = 0
	s, err := g.Sample()
	if err != nil {
		return fmt.Errorf("tick: %w", err)
	}
	st, err := g.loadState()
	if err != nil {
		return fmt.Errorf("tick: %w", err)
	}
	if level := LevelFor(s); level != PhaseNormal {
		if level == PhaseEmergency && st.Phase != PhaseEmergency {
			if err := g.enterEmergency(&st, s); err != nil {
				return err
			}
		}
		if st.Phase == PhaseEmergency {
			return g.stopWorkloads(ctx, &st)
		}
		if st.Phase != PhaseWarning {
			log.Warn("disk guard: disk pressure warning", "avail", s.AvailBytes, "free_inodes", s.FreeInodes)
			st.Phase = PhaseWarning
			return g.saveState(st)
		}
		return nil
	}

	if st.Phase == PhaseEmergency && (st.ManualReleaseRequired || g.debugSessions > 0) {
		return nil
	}
	if st.Phase != PhaseNormal && previous+1 < RecoverySamples {
		g.recoverStreak = previous + 1
		return nil
	}
	if st.Phase == PhaseWarning {
		st.Phase = PhaseNormal
		if err := g.saveState(st); err != nil {
			return err
		}
	}

	err = g.recover(ctx, &st, s)
	if errors.Is(err, ErrDebugActive) || errors.Is(err, ErrNoHeadroom) || errors.Is(err, ErrPressureRemains) {
		return nil
	}
	return err
}

// Capture the restart list before stopping anything. A failed listing leaves
// the gate in place and the next sample retries while pressure persists.
func (g *Guard) stopWorkloads(ctx context.Context, st *State) error {
	var running []string
	err := g.retryOnFullDisk(func() error {
		var err error
		running, err = g.runningContainerNames(ctx)
		return err
	})
	if err != nil {
		return fmt.Errorf("list workloads before stop: %w", err)
	}
	if len(running) == 0 {
		return nil
	}
	updated := mergeNames(st.PendingRestart, running)
	if !slices.Equal(updated, st.PendingRestart) {
		st.PendingRestart = updated
		if err := g.persistEmergency(*st); err != nil {
			return fmt.Errorf("save workloads before stop: %w", err)
		}
	}
	g.escalate(ctx, st)
	return nil
}

func (g *Guard) enterEmergency(st *State, s Sample) error {
	log.Warn("disk guard: disk pressure emergency",
		"avail", s.AvailBytes, "emergency", EmergencyThreshold(s.TotalBytes),
		"free_inodes", s.FreeInodes)

	st.Phase = PhaseEmergency
	if !st.LastRecoveryAt.IsZero() && g.Now().Sub(st.LastRecoveryAt) < RecurrenceWindow {
		st.ManualReleaseRequired = true
		log.Warn("disk guard: rapid recurrence, automatic recovery disabled")
	}
	st.LastEmergencyAt = g.Now()

	return g.persistEmergency(*st)
}

func (g *Guard) persistEmergency(st State) error {
	return g.retryOnFullDisk(func() error {
		return errors.Join(g.saveState(st), g.setEmergencyMarker(true))
	})
}

func (g *Guard) retryOnFullDisk(run func() error) error {
	err := run()
	for range ballastCount - 1 {
		if !isDiskError(err) || !g.Ballast.releaseNext() {
			break
		}
		err = run()
	}
	return err
}

// Only disk errors justify escalating from stop to kill and reboot.
func (g *Guard) escalate(ctx context.Context, st *State) {
	for _, command := range []string{"stop-all", "stop-all", "kill-all"} {
		err := g.helperRun(ctx, command)
		if err == nil {
			err = g.verifyStopped(ctx)
		}
		if err == nil {
			log.Info("disk guard: workloads stopped")
			return
		}
		if !isDiskError(err) {
			log.Warn("disk guard: not escalating", "command", command, "err", err)
			return
		}
		log.Warn("disk guard: disk failure", "command", command, "err", err)
		g.Ballast.releaseNext()
	}
	g.rebootOnce(ctx, st)
}

func (g *Guard) verifyStopped(ctx context.Context) error {
	names, err := g.runningContainerNames(ctx)
	if err != nil {
		return fmt.Errorf("verify stopped: %w", err)
	}
	if len(names) != 0 {
		return fmt.Errorf("verify stopped: containers still running: %s", strings.Join(names, ", "))
	}
	return nil
}

func (g *Guard) helperRun(ctx context.Context, args ...string) error {
	runCtx, cancel := context.WithTimeout(ctx, HelperDeadline)
	defer cancel()
	if err := g.Runner.Run(runCtx, PodmanGuardHelperBin, args); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(args, " "), err)
	}
	return nil
}

func (g *Guard) listContainers(ctx context.Context, subcommand string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, ListDeadline)
	defer cancel()
	var buf strings.Builder
	if err := g.Runner.Run(runCtx, PodmanGuardHelperBin, []string{subcommand}, executil.WithStdout(&buf)); err != nil {
		return "", fmt.Errorf("%s: %w", subcommand, err)
	}
	return buf.String(), nil
}

func (g *Guard) runningContainerNames(ctx context.Context) ([]string, error) {
	out, err := g.listContainers(ctx, "list-running")
	if err != nil {
		return nil, err
	}
	names := strings.Fields(out)
	slices.Sort(names)
	return names, nil
}

type containerInfo struct {
	project, service, workingDir string
}

func composeLabels(out string) map[string]containerInfo {
	containers := make(map[string]containerInfo)
	for line := range strings.SplitSeq(out, "\n") {
		name, labels, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		project, labels, _ := strings.Cut(labels, "\t")
		service, dir, _ := strings.Cut(labels, "\t")
		containers[name] = containerInfo{project, service, dir}
	}
	return containers
}

func (g *Guard) restartWorkloads(ctx context.Context, names []string) []string {
	if len(names) == 0 {
		return nil
	}
	if g.Workloads == nil {
		log.Warn("disk guard: workload checks unavailable")
		return names
	}
	checkCtx, cancel := context.WithTimeout(ctx, HelperDeadline)
	defer cancel()
	if err := g.Workloads.CheckStorageMounts(checkCtx); err != nil {
		log.Warn("disk guard: waiting for storage mounts", "err", err)
		return names
	}
	out, err := g.listContainers(ctx, "list-all")
	if err != nil {
		log.Warn("disk guard: cannot list containers for recovery", "err", err)
		return names
	}

	containers := composeLabels(out)
	var pending []string
	for _, name := range names {
		info, ok := containers[name]
		if !ok {
			continue
		}
		configured, err := g.Workloads.ConfiguredService(info.project, info.service, info.workingDir)
		if err == nil && configured {
			err = g.helperRun(ctx, "start", name)
		}
		if err != nil {
			log.Warn("disk guard: restart container", "container", name, "err", err)
			pending = append(pending, name)
		}
	}
	return pending
}

// Never reboot without a durable marker and an installed autostart gate.
func (g *Guard) rebootOnce(ctx context.Context, st *State) {
	if st.RebootRequested {
		log.Warn("disk guard: reboot already requested, not rebooting again")
		return
	}
	if !fileExists(g.GateBinary) || !fileExists(g.GateDropin) {
		log.Warn("disk guard: boot gate missing, not rebooting")
		return
	}
	if err := g.setRebootMarker(true); err != nil {
		log.Warn("disk guard: durable reboot marker missing, not rebooting", "err", err)
		return
	}
	st.RebootRequested = true
	if err := g.saveState(*st); err != nil {
		log.Warn("disk guard: save state before reboot", "err", err)
	}

	log.Warn("disk guard: rebooting to recover from disk emergency")
	runCtx, cancel := context.WithTimeout(ctx, RebootDeadline)
	defer cancel()
	if err := g.Runner.Run(runCtx, MachineHelperBin, []string{"reboot"}); err != nil {
		log.Warn("disk guard: reboot failed", "err", err)
	}
}

func (st State) needsRecovery() bool {
	return st.Phase == PhaseEmergency || len(st.PendingRestart) > 0
}

func (g *Guard) recover(ctx context.Context, st *State, s Sample) error {
	if g.debugSessions > 0 {
		return ErrDebugActive
	}

	if err := g.Ballast.Restore(s); err != nil {
		return fmt.Errorf("recover: %w", err)
	}
	if !st.needsRecovery() {
		return nil
	}
	s2, err := g.Sample()
	if err != nil {
		return fmt.Errorf("recover: recheck: %w", err)
	}
	if LevelFor(s2) != PhaseNormal {
		return ErrPressureRemains
	}
	if _, need := g.Ballast.missing(s2.TotalBytes); need > 0 {
		return fmt.Errorf("recover: reserve still short by %d bytes", need)
	}
	if st.Phase == PhaseEmergency {
		st.Phase = PhaseNormal
		st.ManualReleaseRequired = false
		st.RebootRequested = false
		st.LastRecoveryAt = g.Now()
		// Commit the restart queue before opening the gate. The marker alone
		// keeps writes blocked if recovery is interrupted here.
		if err := g.saveState(*st); err != nil {
			return fmt.Errorf("recover: %w", err)
		}
		if err := g.setRebootMarker(false); err != nil {
			return fmt.Errorf("recover: %w", err)
		}
		if err := g.setEmergencyMarker(false); err != nil {
			return fmt.Errorf("recover: %w", err)
		}
	}
	pending := g.restartWorkloads(ctx, st.PendingRestart)
	if st.Phase == PhaseNormal && slices.Equal(st.PendingRestart, pending) {
		return nil
	}
	st.Phase = PhaseNormal
	st.PendingRestart = pending
	return g.saveState(*st)
}

// ManualRelease still requires enough space to restore all reserves.
func (g *Guard) ManualRelease(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	st, err := g.loadStateForRelease()
	if err != nil {
		return fmt.Errorf("manual release: %w", err)
	}
	if !st.needsRecovery() {
		return ErrNotActive
	}

	s, err := g.Sample()
	if err != nil {
		return fmt.Errorf("manual release: %w", err)
	}
	err = g.recover(ctx, &st, s)
	if errors.Is(err, ErrDebugActive) && st.ManualReleaseRequired {
		// Record the operator's approval so the monitor can finish after debug.
		st.ManualReleaseRequired = false
		if err := g.saveState(st); err != nil {
			return fmt.Errorf("manual release: %w", err)
		}
	}
	if err != nil {
		return fmt.Errorf("manual release: %w", err)
	}
	if len(st.PendingRestart) > 0 {
		return ErrRestartPending
	}
	return nil
}

func (g *Guard) loadStateForRelease() (State, error) {
	st, err := g.loadState()
	if !errors.Is(err, errCorruptState) {
		return st, err
	}
	log.Warn("disk guard: state is corrupt, backing it up", "err", err)
	// Without a marker a missing state file means normal operation. Keep
	// the gate closed across the rename, failed preflight and process restarts.
	if err := g.setEmergencyMarker(true); err != nil {
		return State{}, fmt.Errorf("guard corrupt state: %w", err)
	}
	backup := g.statePath() + ".corrupt"
	if err := os.Rename(g.statePath(), backup); err != nil {
		return State{}, fmt.Errorf("backup corrupt state: %w", err)
	}
	return g.loadState()
}

func isDiskError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{
		"no space left",
		"enospc",
		"disk quota exceeded",
		"disk full",
		"not enough space",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}
