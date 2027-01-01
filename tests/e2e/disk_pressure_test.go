// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"altlinux.space/alt-atomic/selenite/internal/diskguard"
	"altlinux.space/alt-atomic/selenite/tests/e2e/internal/e2etest"
)

const (
	diskGuardStateDir   = diskguard.DefaultStateDir
	diskGuardStateFile  = diskGuardStateDir + "/state.json"
	diskGuardMarkerFile = diskGuardStateDir + "/emergency"
	diskGuardBallastDir = diskguard.DefaultBallastDir

	controllerUID = "851:851"

	diskGuardStackImage = "registry.altlinux.org/sisyphus/distroless-toybox:latest"
)

const diskGuardStack = `services:
  runner:
    image: ` + diskGuardStackImage + `
    command: sh -c 'while true; do date; sleep 1; done'
    restart: always
  oneshot:
    image: ` + diskGuardStackImage + `
    command: sh -c 'echo oneshot-done'
    restart: "no"
`

func activateDiskEmergency(t *testing.T, client *e2etest.Client, stopped ...string) {
	t.Helper()
	ids, err := json.Marshal(stopped)
	require.NoError(t, err)
	state := fmt.Sprintf(`{"phase":"emergency","emergency":true,"manual_release_required":true,"pending_restart":%s}`, ids)

	client.WriteHostFile(t, diskGuardStateFile, state)
	client.WriteHostFile(t, diskGuardMarkerFile, "selenite disk guard: emergency\n")
	client.RunHostCmdVerified(t,
		"sh -c 'chown -R "+controllerUID+" "+diskGuardStateDir+
			" && sync && stat -c %u:%g "+diskGuardStateDir+"'",
		controllerUID)
}

func requireGateExit(t *testing.T, client *e2etest.Client, want string) {
	t.Helper()
	client.RunHostCmdVerified(t, diskguard.GateBinaryPath+" _diskguard-gate; echo gate-exit=$?.", "gate-exit="+want+".")
}

func requireBlocked(t *testing.T, client *e2etest.Client, cmd, stdin string) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		out, err := client.TryRun(cmd, strings.NewReader(stdin))
		require.Error(t, err, "%q must be blocked\noutput: %s", cmd, out)
		if strings.Contains(out, "disk pressure emergency") {
			return
		}
		if strings.Contains(out, "Error:") {
			t.Fatalf("%q failed with an unexpected error\noutput: %s", cmd, out)
		}
		if time.Now().After(deadline) {
			t.Fatalf("%q did not report the disk emergency within 60s\nlast output: %s\nlast error: %v", cmd, out, err)
		}
		client.Redial(t)
		time.Sleep(3 * time.Second)
	}
}

func ballastSize(t *testing.T, client *e2etest.Client, index int) int64 {
	t.Helper()
	out := client.HostCmd(t, fmt.Sprintf("stat -c '%%s %%b' %s/%d", diskGuardBallastDir, index))
	fields := strings.Fields(out)
	require.Len(t, fields, 2, "stat output for ballast %d: %q", index, out)
	size, err := strconv.ParseInt(fields[0], 10, 64)
	require.NoError(t, err)
	blocks, err := strconv.ParseInt(fields[1], 10, 64)
	require.NoError(t, err)
	require.GreaterOrEqual(t, blocks*512, size, "ballast %d must be physically allocated", index)
	return size
}

func runWithRetry(t *testing.T, client *e2etest.Client, cmd string, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		out, err := client.TryRun(cmd, nil)
		if err == nil {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("command %q did not succeed within %s\nlast output: %s\nlast error: %v", cmd, timeout, out, err)
		}
		client.Redial(t)
		time.Sleep(3 * time.Second)
	}
}

func stackContainer(t *testing.T, client *e2etest.Client, stackName, service string) string {
	t.Helper()
	out := client.Run(t, "stack ps "+stackName)
	var names []string
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && strings.Contains(fields[len(fields)-1], service) {
			names = append(names, fields[len(fields)-1])
		}
	}
	require.Len(t, names, 1, "container of service %q not found exactly once in: %s", service, out)
	return names[0]
}

func containerLine(t *testing.T, out, container string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, container) {
			return line
		}
	}
	t.Fatalf("container %q not found in: %s", container, out)
	return ""
}

func requireContainerStopped(t *testing.T, client *e2etest.Client, stackName, container string) {
	t.Helper()
	out := runWithRetry(t, client, "stack ps "+stackName, 60*time.Second)
	line := containerLine(t, out, container)
	require.NotContains(t, line, "Up", "container %q must not be running\nline: %s", container, line)
}

func TestDiskGuardBallastAndStatus(t *testing.T) {
	t.Parallel()
	client := e2etest.BootVMProvisioned(t)

	e2etest.Step(t, "machine info hides the details while the pressure is normal", func(t *testing.T) {
		out := client.Run(t, "machine info")
		require.Contains(t, out, "Disk Pressure:  normal")
		require.NotContains(t, out, "Recovery:")
		require.NotContains(t, out, "Stopped workloads:")
	})

	e2etest.Step(t, "ballast is physically allocated", func(t *testing.T) {
		for i := 1; i <= 4; i++ {
			size := ballastSize(t, client, i)
			require.GreaterOrEqual(t, size, int64(64<<20))
			require.LessOrEqual(t, size, int64(256<<20))
		}
	})

	e2etest.Step(t, "the podman-restart boot gate is shipped", func(t *testing.T) {
		client.RequireHostFileContains(t, diskguard.GateDropinPath, "ExecCondition="+diskguard.GateBinaryPath+" _diskguard-gate",
			"Restart=on-failure", "RestartSec=60s")
	})

	e2etest.Step(t, "the gate allows autostart without an emergency", func(t *testing.T) {
		requireGateExit(t, client, "0")
	})
}

func TestDiskGuardEmergencyBlocksAndRelease(t *testing.T) {
	t.Parallel()
	client := e2etest.BootVMProvisioned(t)
	const stackName = "disk-guard"

	e2etest.Step(t, "deploy stack", func(t *testing.T) {
		client.DeployStack(t, stackName, diskGuardStack)
		client.WaitStackRunning(t, stackName)
	})

	var runnerContainer, oneshotContainer string
	e2etest.Step(t, "capture the container names", func(t *testing.T) {
		runnerContainer = stackContainer(t, client, stackName, "runner")
		oneshotContainer = stackContainer(t, client, stackName, "oneshot")
		t.Logf("containers: runner=%s oneshot=%s", runnerContainer, oneshotContainer)
	})

	e2etest.Step(t, "the one-shot sibling is not running", func(t *testing.T) {
		requireContainerStopped(t, client, stackName, oneshotContainer)
	})

	e2etest.Step(t, "seed the durable emergency state", func(t *testing.T) {
		activateDiskEmergency(t, client, runnerContainer, "gone_test_1")
	})

	e2etest.Step(t, "machine info surfaces the emergency", func(t *testing.T) {
		out := client.Run(t, "machine info")
		require.Contains(t, out, "Disk Pressure:  emergency")
		require.Contains(t, out, "machine recover")
	})

	e2etest.Step(t, "the boot gate blocks container autostart", func(t *testing.T) {
		requireGateExit(t, client, "1")
	})

	e2etest.Step(t, "starts, pulls and updates are blocked", func(t *testing.T) {
		requireBlocked(t, client, "stack up "+stackName, "")
		requireBlocked(t, client, "stack deploy "+stackName, diskGuardStack)
		requireBlocked(t, client, "machine upgrade", "")
		requireBlocked(t, client, "machine switch some/image", "")
		requireBlocked(t, client, "infra image load", "not-an-image-archive")
		requireBlocked(t, client, "machine config apply", "sysctl:\n  params:\n    kernel.panic: \"1\"\n")
	})

	e2etest.Step(t, "cleanup, logs and debug stay available", func(t *testing.T) {
		require.NotContains(t, client.Run(t, "machine logs -n 5"), "disk pressure emergency")
		require.NotEmpty(t, client.Run(t, "stack ps "+stackName))
		require.Contains(t, client.Debug(t, "echo debug-works"), "debug-works")
	})

	e2etest.Step(t, "the reserve is kept while workloads are running", func(t *testing.T) {
		out := client.Run(t, "machine info")
		require.Contains(t, out, "reserve 256.0M / 256.0M")
	})

	e2etest.Step(t, "config changes are blocked even for access-only updates", func(t *testing.T) {
		requireBlocked(t, client, "machine config apply", storageConfig(client, ""))
	})

	e2etest.Step(t, "manual release restarts the previously running container", func(t *testing.T) {
		out := client.Run(t, "machine recover")
		require.Contains(t, out, "Disk pressure released")
		client.WaitStackRunning(t, stackName)
	})

	e2etest.Step(t, "the stopped sibling is not started by the recovery", func(t *testing.T) {
		requireContainerStopped(t, client, stackName, oneshotContainer)
	})

	e2etest.Step(t, "the emergency is cleared", func(t *testing.T) {
		out := client.Run(t, "machine info")
		require.Contains(t, out, "Disk Pressure:  normal")
		require.False(t, client.HostFileExists(t, diskGuardMarkerFile), "the gate marker must be gone")
		requireGateExit(t, client, "0")
		require.NotContains(t, client.Run(t, "stack up "+stackName), "disk pressure emergency")
	})
}

func TestDiskGuardBootGateBlocksAutostart(t *testing.T) {
	t.Parallel()
	client := e2etest.BootVMProvisioned(t)
	const stack = "alpha"
	current := "name: beta\n" + strings.Replace(diskGuardStack, "restart: always", `restart: "no"`, 1)
	original := current + `  retired:
    image: ` + diskGuardStackImage + `
    command: sh -c 'while true; do sleep 1; done'
    restart: always
`
	client.DeployStack(t, stack, original)
	client.WaitStackRunning(t, stack)
	runner := stackContainer(t, client, stack, "runner")
	retired := stackContainer(t, client, stack, "retired")
	oneshot := stackContainer(t, client, stack, "oneshot")
	out := client.Run(t, "stack ps "+stack)
	for _, name := range []string{runner, retired} {
		require.Contains(t, containerLine(t, out, name), "Up ")
	}

	e2etest.Step(t, "the emergency blocks autostart and manual starts after reboot", func(t *testing.T) {
		activateDiskEmergency(t, client, runner, retired)
		client.Run(t, "machine reboot")
		client.Reconnect(t, 240*time.Second)
		require.Contains(t, runWithRetry(t, client, "machine info", time.Minute), "Disk Pressure:  emergency")
		requireContainerStopped(t, client, stack, runner)
		requireContainerStopped(t, client, stack, retired)
		requireBlocked(t, client, "stack up "+stack, "")
	})

	e2etest.Step(t, "the reserve is freed for the debug session", func(t *testing.T) {
		requireGateExit(t, client, "1")
		require.Contains(t, runWithRetry(t, client, "machine info", time.Minute), "reserve 192.0M / 256.0M")
		client.WriteHostFile(t, "/var/lib/selenite-podman-executor/stacks/"+stack+"/compose.yml", current)
	})

	e2etest.Step(t, "recover only the configured service with the overridden project name", func(t *testing.T) {
		require.Contains(t, runWithRetry(t, client, "machine recover", time.Minute), "Disk pressure released")
		out := runWithRetry(t, client, "stack ps "+stack, time.Minute)
		require.Contains(t, containerLine(t, out, runner), "Up ")
		requireContainerStopped(t, client, stack, oneshot)
		requireContainerStopped(t, client, stack, retired)
	})

	e2etest.Step(t, "the removed service stays down past the systemd retry interval", func(t *testing.T) {
		time.Sleep(65 * time.Second)
		requireContainerStopped(t, client, stack, retired)
	})
}

func TestDiskGuardBootRetriesAfterWarning(t *testing.T) {
	client := e2etest.BootVMProvisioned(t)
	const stack = "disk-guard-warning"
	const filler = "/var/lib/diskguard-warning-filler"
	client.DeployStack(t, stack, diskGuardStack)
	client.WaitStackRunning(t, stack)
	runner := stackContainer(t, client, stack, "runner")

	// Leave room for boot-time writes on both sides of the warning band.
	total, available := varFSUsage(t, client)
	target := (diskguard.WarningThreshold(total) + diskguard.EmergencyThreshold(total)) / 2
	require.Greater(t, available, diskguard.WarningThreshold(total))
	client.RunHostCmdVerified(t, fmt.Sprintf("sh -c 'dd if=/dev/zero of=%s bs=1M count=%d && sync && echo filled'",
		filler, (available-target)>>20), "filled")
	waitDiskInfo(t, client, "Disk Pressure:  warning", time.Minute)

	client.Run(t, "machine reboot")
	client.Reconnect(t, 240*time.Second)
	requireGateExit(t, client, "255")
	requireContainerStopped(t, client, stack, runner)
	require.Contains(t, runWithRetry(t, client, "machine info", time.Minute), "Disk Pressure:  warning")

	client.RunHostCmdVerified(t, "sh -c 'rm -f "+filler+" && sync && echo cleared'", "cleared")
	requireGateExit(t, client, "0")
	client.WaitStackRunning(t, stack)
}
