// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package compose

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"

	"altlinux.space/alt-atomic/selenite/internal/diskguard"
	"altlinux.space/alt-atomic/selenite/internal/executil"
)

var BaseStackDir = "/var/lib/selenite-podman-executor"

const (
	StacksSubdir = "stacks"
	ExecutorBin  = "/usr/libexec/selenite-controller/podman-compose-helper"

	storageHelperBin = "/usr/libexec/selenite-controller/storage-helper"
)

type Manager struct {
	baseDir string
	runner  executil.Runner
	guard   *diskguard.Guard
}

func NewManager() *Manager {
	return &Manager{
		baseDir: BaseStackDir,
		runner:  executil.ExecRunner{},
		guard:   diskguard.Default(),
	}
}

func (m *Manager) stackPath(name string) string {
	return filepath.Join(m.baseDir, StacksSubdir, name)
}

func (m *Manager) run(ctx context.Context, w io.Writer, workDir string, args ...string) error {
	if err := m.runner.Run(ctx, ExecutorBin, slices.Concat([]string{workDir}, args), executil.WithCombinedOutput(w)); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	return nil
}

func (m *Manager) CheckStorageMounts(ctx context.Context) error {
	if err := m.runner.Run(ctx, storageHelperBin, []string{"check"}); err != nil {
		return fmt.Errorf("storage mounts are not ready: %w", err)
	}
	return nil
}

func (m *Manager) checkStart(ctx context.Context, name, operation string) error {
	if err := validateName(name); err != nil {
		return err
	}
	if err := m.guard.Check(diskguard.OpWorkloadStart); err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	return m.CheckStorageMounts(ctx)
}

func (m *Manager) Deploy(ctx context.Context, name string, r io.Reader, w io.Writer) error {
	if err := m.checkStart(ctx, name, "deploy"); err != nil {
		return err
	}
	path := m.stackPath(name)

	// group write is required: stacks dir has sgid 2770
	// (_selenite-podman-executor:_selenite-workloads),
	// so group members must be able to traverse it
	//gosec:disable G301 -- Expected
	if err := os.MkdirAll(path, 0o770); err != nil {
		return fmt.Errorf("create stack dir: %w", err)
	}

	// group read is required: _selenite-podman-executor
	// must be able to read compose.yml written by _selenite-controller
	f, err := os.OpenFile(filepath.Join(path, "compose.yml"), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o640) //gosec:disable G302,G304 -- Expected
	if err != nil {
		return fmt.Errorf("open compose.yml: %w", err)
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		return fmt.Errorf("io.Copy to compose.yml: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close compose.yml: %w", err)
	}
	return m.run(ctx, w, path, "up", "-d")
}

func (m *Manager) Remove(ctx context.Context, name string, w io.Writer) error {
	if err := validateName(name); err != nil {
		return err
	}

	if err := m.Down(ctx, name, w); err != nil {
		return fmt.Errorf("down: %w", err)
	}

	if err := os.RemoveAll(m.stackPath(name)); err != nil {
		return fmt.Errorf("remove all: %w", err)
	}

	return nil
}

func (m *Manager) Up(ctx context.Context, name string, w io.Writer) error {
	if err := m.checkStart(ctx, name, "up"); err != nil {
		return err
	}
	return m.run(ctx, w, m.stackPath(name), "up", "-d")
}

func (m *Manager) Down(ctx context.Context, name string, w io.Writer) error {
	if err := validateName(name); err != nil {
		return err
	}
	return m.run(ctx, w, m.stackPath(name), "down")
}

func (m *Manager) Ps(ctx context.Context, name string, w io.Writer) error {
	if err := validateName(name); err != nil {
		return err
	}
	return m.run(ctx, w, m.stackPath(name), "ps")
}

func (m *Manager) Logs(ctx context.Context, name string, follow bool, service string, w io.Writer) error {
	if err := validateName(name); err != nil {
		return err
	}
	args := []string{"logs"}
	if follow {
		args = append(args, "-f")
	}
	if service != "" {
		args = append(args, service)
	}
	return m.run(ctx, w, m.stackPath(name), args...)
}

type ExecOptions struct {
	User    string
	Workdir string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	// Terminal requires all three streams to point to the PTY slave.
	Terminal bool
	Term     string
}

// Exec returns a wrapped *executil.ExitError for nonzero exit codes.
func (m *Manager) Exec(ctx context.Context, name, service string, command []string, opts ExecOptions) error {
	if err := validateName(name); err != nil {
		return err
	}
	if err := validateService(service); err != nil {
		return err
	}
	if len(command) == 0 || command[0] == "" {
		return errors.New("command is required")
	}

	args := []string{"exec"}
	if !opts.Terminal {
		args = append(args, "-T")
	}
	if opts.User != "" {
		args = append(args, "--user="+opts.User)
	}
	if opts.Workdir != "" {
		args = append(args, "--workdir="+opts.Workdir)
	}
	args = append(args, service)
	args = append(args, command...)

	runOpts := []executil.Option{
		executil.WithStdin(opts.Stdin),
		executil.WithStdout(opts.Stdout),
		executil.WithStderr(opts.Stderr),
	}
	if opts.Terminal {
		runOpts = append(runOpts, executil.WithJobControl())
	}
	if opts.Term != "" {
		runOpts = append(runOpts, executil.WithEnv("TERM", opts.Term))
	}

	return m.runStreaming(ctx, name, args, runOpts...)
}

func (m *Manager) runStreaming(ctx context.Context, name string, args []string, opts ...executil.Option) error {
	if err := m.runner.Run(ctx, ExecutorBin, slices.Concat([]string{m.stackPath(name)}, args), opts...); err != nil {
		if exitErr := executil.ExitErrorFrom(err); exitErr != nil {
			return fmt.Errorf("run: %w", exitErr)
		}
		return fmt.Errorf("run: %w", err)
	}
	return nil
}

func (m *Manager) Show(name string, w io.Writer) error {
	if err := validateName(name); err != nil {
		return err
	}

	// name is validated above, so the path cannot escape the stacks dir
	data, err := os.ReadFile(filepath.Join(m.stackPath(name), "compose.yml")) //gosec:disable G304 -- Expected
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("stack %q not found", name)
		}
		return fmt.Errorf("read compose.yml: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("write compose.yml: %w", err)
	}
	return nil
}

func (m *Manager) List() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(m.baseDir, StacksSubdir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read stacks dir: %w", err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

var ErrCopyArgs = errors.New("expected - service:path or service:path -")

// ValidateCopyArgs prevents cp from reading or writing paths on the host.
func ValidateCopyArgs(args []string) error {
	if len(args) != 2 || (args[0] == "-") == (args[1] == "-") {
		return ErrCopyArgs
	}
	endpoint := args[0]
	if endpoint == "-" {
		endpoint = args[1]
	}
	service, path, _ := strings.Cut(endpoint, ":")
	if service == "" || path == "" {
		return ErrCopyArgs
	}
	return validateService(service)
}

func (m *Manager) Copy(ctx context.Context, name string, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if err := validateName(name); err != nil {
		return err
	}
	if err := ValidateCopyArgs(args); err != nil {
		return err
	}
	if args[0] != "-" {
		stdin = nil
	}
	return m.runStreaming(ctx, name, []string{"cp", args[0], args[1]},
		executil.WithStdin(stdin), executil.WithStdout(stdout), executil.WithStderr(stderr))
}

func (m *Manager) ConfiguredService(project, service, workingDir string) (bool, error) {
	// Compose's top-level name can override the project. Only use the project
	// as the stack name for containers without a working directory label.
	stack := project
	if workingDir != "" {
		stack = filepath.Base(workingDir)
		if workingDir != m.stackPath(stack) {
			return false, nil
		}
	}
	if !validName.MatchString(stack) || service == "" {
		return false, nil
	}
	//gosec:disable G304 -- path is built from a validated stack name
	b, err := os.ReadFile(filepath.Join(m.stackPath(stack), "compose.yml"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read compose file for %s: %w", stack, err)
	}
	var cfg struct {
		Services map[string]any `yaml:"services"`
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return false, fmt.Errorf("parse compose file for %s: %w", stack, err)
	}
	_, ok := cfg.Services[service]
	return ok, nil
}
