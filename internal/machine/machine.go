// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package machine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/goccy/go-yaml"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/tiendc/go-deepcopy"

	"altlinux.space/alt-atomic/selenite/internal/diskguard"
	"altlinux.space/alt-atomic/selenite/internal/executil"
	"altlinux.space/alt-atomic/selenite/internal/machine/config/patch"
	config "altlinux.space/alt-atomic/selenite/internal/machine/config/v1"
	"altlinux.space/alt-atomic/selenite/internal/version"
)

const (
	ExecutorBin = "/usr/libexec/selenite-controller/selenite-machine-helper"
)

type machineManager struct {
	runner executil.Runner
	store  config.Store
	guard  *diskguard.Guard
}

func New() *machineManager {
	return &machineManager{
		runner: executil.ExecRunner{},
		store:  config.ConfigStore{},
		guard:  diskguard.Default(),
	}
}

func (m *machineManager) run(ctx context.Context, w io.Writer, args ...string) error {
	if err := m.runner.Run(ctx, ExecutorBin, args, executil.WithCombinedOutput(w)); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	return nil
}

func (m *machineManager) Stats(_ context.Context, w io.Writer) error {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return fmt.Errorf("stats: read uptime: %w", err)
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return fmt.Errorf("stats: unexpected /proc/uptime format")
	}
	secs, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return fmt.Errorf("stats: parse uptime: %w", err)
	}

	memStat, err := mem.VirtualMemory()
	if err != nil {
		return fmt.Errorf("stats: read meminfo: %w", err)
	}

	var stat syscall.Statfs_t
	if err := syscall.Statfs("/var", &stat); err != nil {
		return fmt.Errorf("stats: statfs: %w", err)
	}
	if stat.Bsize < 0 {
		return fmt.Errorf("stats: statfs: negative block size %d", stat.Bsize)
	}
	diskTotal := stat.Blocks * uint64(stat.Bsize)
	diskFree := stat.Bfree * uint64(stat.Bsize)
	diskUsed := diskTotal - diskFree

	_, _ = fmt.Fprintf(w,
		"Uptime:   %s\nMemory:   %s / %s used\nDisk:     %s / %s used\n",
		formatUptime(int(secs)),
		formatBytes(memStat.Used), formatBytes(memStat.Total),
		formatBytes(diskUsed), formatBytes(diskTotal),
	)
	return nil
}

type imageInfoResult struct {
	Data struct {
		BootedImage struct {
			Image struct {
				Status struct {
					Booted struct {
						Image struct {
							Image struct {
								Image     string `json:"image"`
								Transport string `json:"transport"`
							} `json:"image"`
							ImageDigest string `json:"imageDigest"`
							Timestamp   string `json:"timestamp"`
							Version     any    `json:"version"`
						} `json:"image"`
					} `json:"booted"`
				} `json:"status"`
			} `json:"image"`
			Status string `json:"status"`
		} `json:"bootedImage"`
	} `json:"data"`
	Error any `json:"error"`
}

func (m *machineManager) imageInfo(ctx context.Context) (imageInfoResult, error) {
	var imgBuf bytes.Buffer
	if err := m.runner.Run(ctx, ExecutorBin, []string{"image-info"}, executil.WithCombinedOutput(&imgBuf)); err != nil {
		return imageInfoResult{}, fmt.Errorf("info: image: %w", err)
	}
	var imgResult imageInfoResult
	if err := json.Unmarshal(imgBuf.Bytes(), &imgResult); err != nil {
		return imageInfoResult{}, fmt.Errorf("info: parse image: %w", err)
	}
	return imgResult, nil
}

func (m *machineManager) Info(ctx context.Context, w io.Writer) error {
	cpuModel, cpuCores, err := readCPUInfo()
	if err != nil {
		return fmt.Errorf("info: cpu: %w", err)
	}

	memStat, err := mem.VirtualMemory()
	if err != nil {
		return fmt.Errorf("info: mem: %w", err)
	}

	swapStat, err := mem.SwapMemory()
	if err != nil {
		return fmt.Errorf("info: swap: %w", err)
	}

	disk, err := m.guard.Sample()
	if err != nil {
		return fmt.Errorf("info: disk: %w", err)
	}

	kernel, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return fmt.Errorf("info: kernel: %w", err)
	}

	podmanVer := podmanVersion(ctx, m.runner)

	_, _ = fmt.Fprintf(w, "CPU:            %s (%d cores)\n", cpuModel, cpuCores)
	_, _ = fmt.Fprintf(w, "Memory:         %s / %s\n", formatBytes(memStat.Used), formatBytes(memStat.Total))
	if swapStat.Total > 0 {
		_, _ = fmt.Fprintf(w, "Swap:           %s / %s\n", formatBytes(swapStat.Used), formatBytes(swapStat.Total))
	} else {
		_, _ = fmt.Fprintf(w, "Swap:           none\n")
	}
	m.writeDiskInfo(w, disk.TotalBytes, disk.AvailBytes)
	_, _ = fmt.Fprintf(w, "Kernel:         %s\n", strings.TrimSpace(string(kernel)))
	_, _ = fmt.Fprintf(w, "Podman:         %s\n", podmanVer.Version)
	_, _ = fmt.Fprintf(w, "Podman Compose: %s\n", podmanVer.ComposeVersion)
	_, _ = fmt.Fprintf(w, "Version:        %s\n", version.Version)
	_, _ = fmt.Fprintf(w, "Git:            %s\n", version.GitCommit)
	_, _ = fmt.Fprintf(w, "Go:             %s\n", runtime.Version())

	imgResult, err := m.imageInfo(ctx)
	if err != nil {
		return fmt.Errorf("imageInfo: %w", err)
	}
	booted := imgResult.Data.BootedImage
	img := booted.Image.Status.Booted.Image
	_, _ = fmt.Fprintf(w, "Image Status:   %s\n", booted.Status)
	if img.Image.Image != "" {
		_, _ = fmt.Fprintf(w, "Image:          %s:%s\n", img.Image.Transport, img.Image.Image)
	}
	if img.ImageDigest != "" {
		_, _ = fmt.Fprintf(w, "Digest:         %s\n", img.ImageDigest)
	}
	if img.Timestamp != "" {
		_, _ = fmt.Fprintf(w, "Timestamp:      %s\n", img.Timestamp)
	}
	return nil
}

func (m *machineManager) Reboot(ctx context.Context, w io.Writer) error {
	_, _ = fmt.Fprintln(w, "Rebooting...")
	err := m.run(ctx, w, "reboot")
	if err != nil {
		return fmt.Errorf("reboot: %w", err)
	}
	return nil
}

func (m *machineManager) Upgrade(ctx context.Context, w io.Writer) error {
	if err := m.guard.Check(diskguard.OpSystemUpdate); err != nil {
		return fmt.Errorf("upgrade: %w", err)
	}
	if err := m.run(ctx, w, "bootc-upgrade"); err != nil {
		return fmt.Errorf("upgrade: %w", err)
	}
	return nil
}

func (m *machineManager) Rollback(ctx context.Context, w io.Writer) error {
	if err := m.run(ctx, w, "bootc-rollback"); err != nil {
		return fmt.Errorf("rollback: %w", err)
	}
	return nil
}

func (m *machineManager) Switch(ctx context.Context, w io.Writer, image string) error {
	if err := m.guard.Check(diskguard.OpSystemUpdate); err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	if err := m.run(ctx, w, "bootc-switch", image); err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	return nil
}

func (m *machineManager) Dmesg(ctx context.Context, w io.Writer, ctime bool, level string, follow bool) error {
	args := []string{"dmesg"}
	if ctime {
		args = append(args, "--ctime")
	}
	if level != "" {
		args = append(args, "--level", level)
	}
	if follow {
		args = append(args, "--follow")
	}
	if err := m.run(ctx, w, args...); err != nil {
		return fmt.Errorf("dmesg: %w", err)
	}
	return nil
}

func (m *machineManager) Logs(ctx context.Context, w io.Writer, lines int, follow bool, unit string) error {
	args := []string{"journalctl", "--no-pager", "--output=short-iso"}
	if lines >= 0 {
		args = append(args, "-n", strconv.Itoa(lines))
	}
	if follow {
		args = append(args, "-f")
	}
	if unit != "" {
		args = append(args, "-u", unit)
	}
	if err := m.run(ctx, w, args...); err != nil {
		return fmt.Errorf("logs: %w", err)
	}
	return nil
}

func (m *machineManager) ApplyConfig(ctx context.Context, r io.Reader, w io.Writer) error {
	buf, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("ReadAll: %w", err)
	}

	cfg, err := config.ParseMachineConfig(buf)
	if err != nil {
		return fmt.Errorf("parseMachineConfig: %w", err)
	}

	prev, err := m.store.Load()
	if err != nil {
		return fmt.Errorf("load previous config: %w", err)
	}

	return m.applyConfig(ctx, cfg, prev, "apply config")
}

func (m *machineManager) ApplyPatch(ctx context.Context, r io.Reader, w io.Writer) error {
	dec := yaml.NewDecoder(r)
	var patches [][]byte
	for {
		var value any
		err := dec.Decode(&value)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("decode patch: %w", err)
		}
		valueBytes, err := yaml.Marshal(value)
		if err != nil {
			return fmt.Errorf("marshal patch: %w", err)
		}
		patches = append(patches, valueBytes)
	}

	prev, err := m.store.Load()
	if err != nil {
		return fmt.Errorf("load previous config: %w", err)
	}

	cfg, err := patch.Patch(prev, patches)
	if err != nil {
		return fmt.Errorf("patch: %w", err)
	}

	return m.applyConfig(ctx, cfg, prev, "apply patch")
}

func (m *machineManager) applyConfig(ctx context.Context, cfg, prev *config.MachineConfig, operation string) error {
	if err := m.guard.Check(diskguard.OpConfigChange); err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	applier := config.NewApplier(cfg, prev, m.runner, m.store)
	if err := applier.Apply(ctx); err != nil {
		return fmt.Errorf("apply: %w", err)
	}

	return nil
}

func (m *machineManager) DashboardGetNetwork(ctx context.Context, r io.Reader, w io.Writer) error {
	cfg, err := m.store.Load()
	if err != nil {
		return fmt.Errorf("DashboardGetNetwork: load config: %w", err)
	}

	data := config.MachineConfig{}
	data.Network = cfg.Network

	b, err := config.MarshalConfig(&data)
	if err != nil {
		return fmt.Errorf("show config: marshal: %w", err)
	}
	_, _ = w.Write(b)

	return nil
}

func (m *machineManager) DashboardSetNetwork(ctx context.Context, r io.Reader, w io.Writer) error {
	prev, err := m.store.Load()
	if err != nil {
		return fmt.Errorf("DashboardSetNetwork: load config: %w", err)
	}

	var buffer bytes.Buffer
	_, err = buffer.ReadFrom(r)
	if err != nil {
		return fmt.Errorf("DashboardSetNetwork: read new config: %w", err)
	}

	netCfg, err := config.ParseMachineConfig(buffer.Bytes())
	if err != nil {
		return fmt.Errorf("DashboardSetNetwork: parse new config: %w", err)
	}

	var cfg config.MachineConfig
	err = deepcopy.Copy(&cfg, prev)
	if err != nil {
		return fmt.Errorf("DashboardSetNetwork: copy config: %w", err)
	}
	cfg.Network = netCfg.Network

	if err := m.guard.Check(diskguard.OpConfigChange); err != nil {
		return fmt.Errorf("DashboardSetNetwork: %w", err)
	}

	applier := config.NewNetworkOnlyApplier(&cfg, prev, m.runner, m.store)
	if err := applier.Apply(ctx); err != nil {
		return fmt.Errorf("DashboardSetNetwork: apply: %w", err)
	}

	return nil
}

// Provision performs the first-boot provisioning
func (m *machineManager) Provision(ctx context.Context, w io.Writer, authorizedKey string) error {
	cfg, err := m.store.Load()
	if err != nil {
		return fmt.Errorf("provision: load config: %w", err)
	}

	cfg.Access.Users = []config.User{{
		Name:  "provisioner",
		Roles: []string{"root"},
		Keys:  []string{strings.TrimRight(authorizedKey, "\n")},
	}}

	if err := m.store.Save(cfg); err != nil {
		return fmt.Errorf("provision: save config: %w", err)
	}
	_, _ = fmt.Fprintln(w, "Provisioning complete.")
	return nil
}

// ShowConfig writes the currently stored machine config as YAML.
func (m *machineManager) ShowConfig(_ context.Context, w io.Writer) error {
	cfg, err := m.store.Load()
	if err != nil {
		return fmt.Errorf("show config: load: %w", err)
	}
	b, err := config.MarshalConfig(cfg)
	if err != nil {
		return fmt.Errorf("show config: marshal: %w", err)
	}
	_, _ = w.Write(b)
	return nil
}

func (m *machineManager) writeDiskInfo(w io.Writer, total, available uint64) {
	_, _ = fmt.Fprintf(w, "Disk:           %s / %s\n", formatBytes(total-available), formatBytes(total))
	status, err := m.guard.Status(total)
	if err != nil {
		_, _ = fmt.Fprintln(w, "Disk Pressure:  unknown")
		return
	}
	pressure := string(status.Phase)
	if status.Phase == diskguard.PhaseEmergency {
		pressure += fmt.Sprintf(" (free %s, reserve %s / %s)", formatBytes(available), formatBytes(status.ReserveRemainingBytes), formatBytes(status.ReserveTotalBytes))
	}
	if status.ManualReleaseRequired {
		pressure += " (run 'machine recover')"
	}
	_, _ = fmt.Fprintln(w, "Disk Pressure:  "+pressure)
}

func (m *machineManager) Recover(ctx context.Context, w io.Writer) error {
	err := m.guard.ManualRelease(ctx)
	switch {
	case err == nil:
		_, _ = fmt.Fprintln(w, "Disk pressure released. Previously running containers are restarted.")
		return nil
	case errors.Is(err, diskguard.ErrRestartPending):
		_, _ = fmt.Fprintln(w, "Disk pressure released. Some containers are waiting to restart. The controller will retry automatically.")
		return nil
	case errors.Is(err, diskguard.ErrDebugActive):
		_, _ = fmt.Fprintln(w, "Disk pressure release is deferred until the debug session ends.")
		return nil
	default:
		return fmt.Errorf("recover: %w", err)
	}
}
