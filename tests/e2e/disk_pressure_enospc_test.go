// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

//go:build e2e

package e2e

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"altlinux.space/alt-atomic/selenite/internal/diskguard"
	"altlinux.space/alt-atomic/selenite/tests/e2e/internal/e2etest"
)

const (
	enospcFillDir      = "/var/tmp/selenite-e2e-enospc"
	enospcAlpineImage  = "docker.io/library/alpine:latest"
	enospcReserveBytes = 64 << 20
	// Hold the coarse fill this far below the emergency threshold.
	enospcEmergencySlack = 32 << 20
)

var (
	enospcFillerSizeRe     = regexp.MustCompile(`FILLER-SIZE:(\d+)`)
	enospcEmergencyAvailRe = regexp.MustCompile(`FILLER-EMERGENCY-AVAIL:(\d+)`)
	enospcAvailRe          = regexp.MustCompile(`free ([0-9.]+)M,`)
	enospcAlpineRunRe      = regexp.MustCompile(`ALPINE-RAN\n[0-9]+\.[0-9]+`)
)

// Fill in one debug session so the reserve stays intact until the Alpine pull.
func enospcFillScript(stopKiB int64) string {
	return `set -eu
D=/host` + enospcFillDir + `
MARKER=/host` + diskGuardMarkerFile + `
STOP=` + strconv.FormatInt(stopKiB, 10) + `
mkdir -p "$D"
deadline=$(( $(date +%s) + 480 ))
write_chunk() {
	chunks=$((chunks + 1))
	if [ "$chunks" -gt "$1" ] || [ "$(date +%s)" -gt "$deadline" ]; then
		echo "filler exceeded its write or time limit"
		exit 1
	fi
	dd if=/dev/zero bs=1M count=32 >>"$D/filler" 2>/dev/null
}

# Flush delayed allocation on Btrfs before deciding whether to keep filling.
chunks=0
while :; do
	sync
	set -- $(df -Pk "$D" | tail -n 1)
	[ "$4" -le "$STOP" ] && break
	write_chunk 256
done

# Wait for the emergency marker and allow two monitor intervals for the stop.
wait_until=$(( $(date +%s) + 120 ))
until [ -e "$MARKER" ]; do
	[ "$(date +%s)" -lt "$wait_until" ] || { echo "emergency marker missing"; exit 1; }
	sleep 5
done
set -- $(df -Pk "$D" | tail -n 1)
echo "FILLER-EMERGENCY-AVAIL:$4"
sleep 30

chunks=0
while write_chunk 128; do sleep 1; done
sync
# Btrfs can defer ENOSPC until fsync. Verify it with an independent 4 KiB write.
rc=0
probe=$(chroot /host dd if=/dev/zero of=` + enospcFillDir + `/probe bs=4096 count=1 conv=fsync 2>&1) || rc=$?
echo "FILLER-PROBE:$rc:$probe"
echo "FILLER-SIZE:$(stat -c %s "$D/filler")"
`
}

// machineInfo reads the disk diagnostics even when the image info fails on the
// full disk.
func machineInfo(t *testing.T, client *e2etest.Client) string {
	t.Helper()
	out, _ := client.TryRun("machine info", nil)
	require.NotEmpty(t, out, "machine info must print disk diagnostics even if the image info fails")
	return out
}

// varFSUsage reports the total and available bytes of the guarded /var file
// system, in the same units the guard samples.
func varFSUsage(t *testing.T, client *e2etest.Client) (total, avail uint64) {
	t.Helper()
	out := client.HostCmd(t, "df -Pk /var")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	fields := strings.Fields(lines[len(lines)-1])
	require.Len(t, fields, 6, "df output: %s", out)
	totalKiB, err := strconv.ParseUint(fields[1], 10, 64)
	require.NoError(t, err, "df total: %s", out)
	availKiB, err := strconv.ParseUint(fields[3], 10, 64)
	require.NoError(t, err, "df avail: %s", out)
	return totalKiB * 1024, availKiB * 1024
}

func waitDiskInfo(t *testing.T, client *e2etest.Client, want string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		out, err := client.TryRun("machine info", nil)
		if strings.Contains(out, want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("machine info did not show %q within %s\nlast output: %s\nlast error: %v",
				want, timeout, out, err)
		}
		client.MaybeRedial(t, err)
		time.Sleep(5 * time.Second)
	}
}

func TestDiskGuardRealEnospcFundsDebugReserve(t *testing.T) {
	client := e2etest.BootVMProvisioned(t)
	const stackName = "disk-guard-enospc"

	var runnerContainer string
	var fillerSize int64
	var totalBytes, initialAvailBytes uint64

	e2etest.Step(t, "the minimal 64 MiB reserve is physically allocated", func(t *testing.T) {
		require.Equal(t, int64(enospcReserveBytes), ballastSize(t, client, 4))
	})

	e2etest.Step(t, "Alpine is not cached in the rootful podman storage", func(t *testing.T) {
		client.RunHostCmdVerified(t,
			"sh -c '/usr/bin/podman rmi "+enospcAlpineImage+" >/dev/null 2>&1; "+
				"if /usr/bin/podman image exists "+enospcAlpineImage+"; "+
				"then echo ALPINE-CACHED; else echo ALPINE-NOT-CACHED; fi'",
			"ALPINE-NOT-CACHED")
	})

	e2etest.Step(t, "deploy the workload the emergency must stop", func(t *testing.T) {
		client.DeployStack(t, stackName, diskGuardStack)
		client.WaitStackRunning(t, stackName)
		runnerContainer = stackContainer(t, client, stackName, "runner")
		t.Logf("runner container: %s", runnerContainer)
	})

	e2etest.Step(t, "the guarded /var file system starts nearly full", func(t *testing.T) {
		totalBytes, initialAvailBytes = varFSUsage(t, client)
		// ~673 MiB is free on the 5 GiB test disk: tight enough to reach a
		// real ENOSPC, but enough to pass the recovery preflight after the
		// cleanup. Raise the alarm if the environment drifts.
		require.Greater(t, initialAvailBytes, diskguard.WarningThreshold(totalBytes)+2*enospcReserveBytes,
			"the test disk must leave free space for the recovery preflight")
		require.Less(t, initialAvailBytes, uint64(1280<<20),
			"the test disk must stay tight (~673 MiB free) for the scenario")
	})

	e2etest.Step(t, "fill the guarded /var file system to a verified ENOSPC", func(t *testing.T) {
		// Pace the fill with the real policy: the coarse fill stops just
		// below the emergency threshold and then waits for the guard.
		emergency := diskguard.EmergencyThreshold(totalBytes)
		stopKiB := (int64(emergency) - int64(enospcEmergencySlack)) / 1024
		require.Greater(t, stopKiB, int64(0), "the emergency threshold must cover the detection slack")
		require.Greater(t, int64(initialAvailBytes), 2*stopKiB*1024,
			"the filler must be able to cross the emergency level")

		// Encode the script to preserve quoting through SSH command parsing.
		script := base64.StdEncoding.EncodeToString([]byte(enospcFillScript(stopKiB)))
		out := client.Debug(t, "sh -c 'echo "+script+" | base64 -d | sh'")
		text := e2etest.PtyText(out)
		require.Contains(t, text, "FILLER-PROBE:1:")
		require.Contains(t, text, "No space left on device", "the probe must fail with ENOSPC")

		m := enospcEmergencyAvailRe.FindStringSubmatch(text)
		require.NotNil(t, m, "emergency detection point not found in: %s", text)
		detectedKiB, err := strconv.ParseInt(m[1], 10, 64)
		require.NoError(t, err)
		require.Greater(t, detectedKiB*1024, int64(enospcEmergencySlack),
			"the emergency must be detected well before ENOSPC\nfiller output: %s", text)

		m = enospcFillerSizeRe.FindStringSubmatch(text)
		require.NotNil(t, m, "filler size not found in: %s", text)
		fillerSize, err = strconv.ParseInt(m[1], 10, 64)
		require.NoError(t, err)
		require.Greater(t, fillerSize, int64(initialAvailBytes/2),
			"the filler must consume the free space\nfiller output: %s", text)
	})

	e2etest.Step(t, "the emergency is active and nothing was freed early", func(t *testing.T) {
		out := machineInfo(t, client)
		require.Contains(t, out, "Disk Pressure:  emergency")
		require.Contains(t, out, "reserve 256.0M / 256.0M",
			"the reserve must be intact\ninfo: %s", out)

		m := enospcAvailRe.FindStringSubmatch(out)
		require.NotNil(t, m, "Free space not found in: %s", out)
		value, err := strconv.ParseFloat(m[1], 64)
		require.NoError(t, err)
		require.Less(t, value, float64(enospcReserveBytes>>20),
			"the free space must stay below the 64 MiB reserve\ninfo: %s", out)
	})

	e2etest.Step(t, "the emergency stopped the workload", func(t *testing.T) {
		requireContainerStopped(t, client, stackName, runnerContainer)
	})

	e2etest.Step(t, "use the debug reserve to inspect and clean up the full disk", func(t *testing.T) {
		// The reserve funds one debug session. Inspect the files before cleanup
		// without pulling a second image onto the still-full disk.
		cmd := fmt.Sprintf("debug %s -- sh -ec 'echo ALPINE-RAN; cat /etc/alpine-release; "+
			"test ! -e /host%s/4; echo BALLAST4-ABSENT; stat -c FILLER-SIZE:%%s /host%s/filler; "+
			"rm -rf /host%s; echo FILLER-CLEANED'", enospcAlpineImage, diskGuardBallastDir, enospcFillDir, enospcFillDir)
		out, err := client.TryRunPTY(cmd)
		require.NoError(t, err, "alpine debug session\noutput: %s", out)
		text := e2etest.PtyText(out)
		require.Regexp(t, enospcAlpineRunRe, text)
		require.Contains(t, text, "BALLAST4-ABSENT")
		m := enospcFillerSizeRe.FindStringSubmatch(text)
		require.NotNil(t, m, "filler size not found in: %s", text)
		require.Equal(t, strconv.FormatInt(fillerSize, 10), m[1], "the guard must leave the filler intact")
		require.Contains(t, text, "FILLER-CLEANED")
	})

	e2etest.Step(t, "the reserve remains released until pressure is stable", func(t *testing.T) {
		out := machineInfo(t, client)
		require.Contains(t, out, "Disk Pressure:  emergency")
		require.Contains(t, out, "reserve 192.0M / 256.0M")
	})

	e2etest.Step(t, "the pressure clears and the reserves are restored", func(t *testing.T) {
		waitDiskInfo(t, client, "Disk Pressure:  normal", 180*time.Second)
		require.Equal(t, int64(enospcReserveBytes), ballastSize(t, client, 4))
		client.WaitStackRunning(t, stackName)
	})
}
