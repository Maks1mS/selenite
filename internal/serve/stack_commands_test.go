// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package serve

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"altlinux.space/alt-atomic/selenite/internal/compose"
	"altlinux.space/alt-atomic/selenite/internal/executil"
	v1 "altlinux.space/alt-atomic/selenite/internal/machine/config/v1"
)

const testStackCompose = "services:\n  web:\n    image: nginx # keep comments\n"

// setupStacks points compose.BaseStackDir at a temp dir holding the given stacks.
func setupStacks(t *testing.T, stacks map[string]string) {
	t.Helper()
	t.Setenv("LC_ALL", "C")
	prev := compose.BaseStackDir
	compose.BaseStackDir = t.TempDir()
	t.Cleanup(func() { compose.BaseStackDir = prev })

	for name, content := range stacks {
		stackDir := filepath.Join(compose.BaseStackDir, compose.StacksSubdir, name)
		require.NoError(t, os.MkdirAll(stackDir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(stackDir, "compose.yml"), []byte(content), 0o640)) //gosec:disable G306 -- Expected
	}
}

// runStackCmd runs the SSH CLI app with the given arguments and returns its output.
func runStackCmd(t *testing.T, ctx context.Context, args ...string) (string, error) {
	t.Helper()
	t.Setenv("LC_ALL", "C")
	app := AppCmd(nil)
	out := &bytes.Buffer{}
	setWritersRecursive(app, out)
	err := app.Run(ctx, append([]string{""}, args...))
	return out.String(), err
}

func stackExecPermCfg(resource, verb string) v1.AccessConfig {
	return v1.AccessConfig{
		Roles: []v1.Role{{
			Name:  "exec-role",
			Rules: []v1.Rules{{Resources: []string{resource}, Verbs: []string{verb}}},
		}},
		Users: []v1.User{{Name: testUser, Roles: []string{"exec-role"}}},
	}
}

func TestStackExecRequiresArguments(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"stack", "exec"}, "stack name required"},
		{[]string{"stack", "exec", "myapp"}, "service name required"},
		{[]string{"stack", "exec", "myapp", "web"}, "command is required"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			ctx := makeRBACCtx(t, v1.AccessConfig{
				Users: []v1.User{{Name: testUser, Roles: []string{}}},
			})
			_, err := runStackCmd(t, ctx, tt.args...)
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestStackExecRequiresInvokePermission(t *testing.T) {
	t.Run("denied without permission", func(t *testing.T) {
		ctx := makeRBACCtx(t, v1.AccessConfig{
			Users: []v1.User{{Name: testUser, Roles: []string{}}},
		})
		_, err := runStackCmd(t, ctx, "stack", "exec", "myapp", "web", "true")
		require.ErrorContains(t, err, "permission denied: invoke stack/myapp")
	})

	t.Run("denied for another stack", func(t *testing.T) {
		ctx := makeRBACCtx(t, stackExecPermCfg("stack/other", "invoke"))
		_, err := runStackCmd(t, ctx, "stack", "exec", "myapp", "web", "true")
		require.ErrorContains(t, err, "permission denied: invoke stack/myapp")
	})

	t.Run("denied for another verb", func(t *testing.T) {
		ctx := makeRBACCtx(t, stackExecPermCfg("stack/myapp", "get"))
		_, err := runStackCmd(t, ctx, "stack", "exec", "myapp", "web", "true")
		require.ErrorContains(t, err, "permission denied: invoke stack/myapp")
	})

	t.Run("allowed with exact permission", func(t *testing.T) {
		ctx := makeRBACCtx(t, stackExecPermCfg("stack/myapp", "invoke"))
		_, err := runStackCmd(t, ctx, "stack", "exec", "myapp", "web", "true")
		// The helper may be missing even when access is granted.
		require.Error(t, err)
		require.NotContains(t, err.Error(), "permission denied")
	})
}

func TestStackExecPassesCommandFlagsThrough(t *testing.T) {
	ctx := makeRBACCtx(t, stackExecPermCfg("stack/myapp", "invoke"))
	_, err := runStackCmd(t, ctx,
		"stack", "exec", "-u", "0", "-w", "/tmp", "myapp", "web", "ls", "-la", "--color=auto", "-e", "x")

	require.Error(t, err)
	require.ErrorContains(t, err, "podman-compose-helper")
	require.NotContains(t, err.Error(), "permission denied")
}

func TestHelpDescribesStackExec(t *testing.T) {
	out := runHelp(t, "help", "stack", "exec")

	require.Contains(t, out, "ssh <server> stack exec [options] <name> <service> <command> [args...]")
	require.Contains(t, out, "Run a command in a service container")
	require.Contains(t, out, "Requires the `invoke` permission on `stack/<name>`.")
	require.Contains(t, out, "EXAMPLES:\n   ssh -t server stack exec myapp web sh")
	require.NotContains(t, out, "```")
}

func TestStackExecHelpIsTranslated(t *testing.T) {
	out := runHelpLang(t, "ru_RU.UTF-8", "help", "stack", "exec")

	require.Contains(t, out, "ПРИМЕРЫ:")
	require.Contains(t, out, "Запустить команду в контейнере сервиса")
	require.Contains(t, out, "права `invoke` для `stack/<name>`")
}

func TestRelayExit(t *testing.T) {
	code, relayed := relayExit(&executil.ExitError{Code: 3})
	require.True(t, relayed)
	require.Equal(t, 3, code)

	code, relayed = relayExit(fmt.Errorf("wrapped: %w", &executil.ExitError{Code: 42}))
	require.True(t, relayed)
	require.Equal(t, 42, code)

	code, relayed = relayExit(errors.New("boom"))
	require.False(t, relayed)
	require.Equal(t, 1, code)

	code, relayed = relayExit(nil)
	require.False(t, relayed)
	require.Equal(t, 1, code)
}

func TestStackShowPrintsSavedComposeExactly(t *testing.T) {
	setupStacks(t, map[string]string{"myapp": testStackCompose})

	out, err := runStackCmd(t, context.Background(), "stack", "show", "myapp")
	require.NoError(t, err)
	require.Equal(t, testStackCompose, out)
}

func TestStackShowRequiresName(t *testing.T) {
	_, err := runStackCmd(t, context.Background(), "stack", "show")
	require.EqualError(t, err, "stack name required")
}

func TestStackShowRejectsInvalidName(t *testing.T) {
	setupStacks(t, map[string]string{"myapp": testStackCompose})

	_, err := runStackCmd(t, context.Background(), "stack", "show", "Bad Name")
	require.ErrorContains(t, err, "invalid stack name")
}

func TestStackShowMissingStack(t *testing.T) {
	setupStacks(t, map[string]string{"myapp": testStackCompose})

	_, err := runStackCmd(t, context.Background(), "stack", "show", "nosuch")
	require.ErrorContains(t, err, `stack "nosuch" not found`)
}

func TestStackShowRBACIsolation(t *testing.T) {
	setupStacks(t, map[string]string{"myapp": testStackCompose, "other": testStackCompose})

	accessCfg := func(resource string, verbs ...string) v1.AccessConfig {
		return v1.AccessConfig{
			Roles: []v1.Role{{
				Name:  "test-role",
				Rules: []v1.Rules{{Resources: []string{resource}, Verbs: verbs}},
			}},
			Users: []v1.User{{Name: testUser, Roles: []string{"test-role"}}},
		}
	}

	t.Run("get does not grant reading the config", func(t *testing.T) {
		ctx := makeRBACCtx(t, accessCfg("stack/*", "get"))
		_, err := runStackCmd(t, ctx, "stack", "show", "myapp")
		require.ErrorContains(t, err, "permission denied:")
	})

	t.Run("get still covers ps and logs", func(t *testing.T) {
		ctx := makeRBACCtx(t, accessCfg("stack/*", "get"))
		for _, args := range [][]string{{"stack", "ps", "myapp"}, {"stack", "logs", "myapp"}} {
			_, err := runStackCmd(t, ctx, args...)
			// The action may fail for unrelated reasons (no podman in tests),
			// but it must not be an RBAC denial.
			if err != nil {
				require.NotContains(t, err.Error(), "permission denied")
			}
		}
	})

	t.Run("read does not grant get", func(t *testing.T) {
		ctx := makeRBACCtx(t, accessCfg("stack/*", "read"))
		_, err := runStackCmd(t, ctx, "stack", "ps", "myapp")
		require.ErrorContains(t, err, "permission denied:")
	})

	t.Run("read is scoped per stack", func(t *testing.T) {
		ctx := makeRBACCtx(t, accessCfg("stack/myapp", "read"))

		out, err := runStackCmd(t, ctx, "stack", "show", "myapp")
		require.NoError(t, err)
		require.Equal(t, testStackCompose, out)

		_, err = runStackCmd(t, ctx, "stack", "show", "other")
		require.ErrorContains(t, err, "permission denied:")
	})

	t.Run("read on stack/* covers every stack", func(t *testing.T) {
		ctx := makeRBACCtx(t, accessCfg("stack/*", "read"))
		out, err := runStackCmd(t, ctx, "stack", "show", "other")
		require.NoError(t, err)
		require.Equal(t, testStackCompose, out)
	})

	t.Run("read on a prefix pattern covers matching stacks", func(t *testing.T) {
		ctx := makeRBACCtx(t, accessCfg("stack/my*", "read"))

		_, err := runStackCmd(t, ctx, "stack", "show", "myapp")
		require.NoError(t, err)

		_, err = runStackCmd(t, ctx, "stack", "show", "other")
		require.ErrorContains(t, err, "permission denied:")
	})

	t.Run("verb wildcard covers read", func(t *testing.T) {
		ctx := makeRBACCtx(t, accessCfg("stack/myapp", "*"))
		_, err := runStackCmd(t, ctx, "stack", "show", "myapp")
		require.NoError(t, err)
	})

	t.Run("root reads any stack config", func(t *testing.T) {
		cfg := v1.AccessConfig{Users: []v1.User{{Name: testUser, Roles: []string{"root"}}}}
		ctx := makeRBACCtx(t, cfg)
		_, err := runStackCmd(t, ctx, "stack", "show", "myapp")
		require.NoError(t, err)
	})

	t.Run("a wildcard name argument cannot broaden access", func(t *testing.T) {
		ctx := makeRBACCtx(t, accessCfg("stack/myapp", "read"))
		_, err := runStackCmd(t, ctx, "stack", "show", "myapp*")
		require.ErrorContains(t, err, "permission denied:")

		// Even when RBAC matches the wildcard pattern, the name is rejected.
		ctx = makeRBACCtx(t, accessCfg("stack/*", "read"))
		_, err = runStackCmd(t, ctx, "stack", "show", "myapp*")
		require.ErrorContains(t, err, "invalid stack name")
	})
}

func TestStackCpArguments(t *testing.T) {
	ctx := makeRBACCtx(t, stackExecPermCfg("stack/myapp", "invoke"))
	for _, args := range [][]string{
		{},
		{"-"},
		{"-", "-"},
		{"web:file", "db:file"},
		{"-", "web:file", "extra"},
		{"-", "/tmp/file"},
		{":file", "-"},
		{"-", "web:"},
	} {
		_, err := runStackCmd(t, ctx, append([]string{"stack", "cp", "myapp"}, args...)...)
		require.ErrorContains(t, err, "expected", args)
	}
	_, err := runStackCmd(t, ctx, "stack", "cp", "myapp", "-", "bad service:file")
	require.ErrorContains(t, err, "invalid service")
}

func TestStackCpRequiresInvoke(t *testing.T) {
	for _, cfg := range []v1.AccessConfig{
		stackExecPermCfg("stack/myapp", "get"),
		stackExecPermCfg("stack/other", "invoke"),
	} {
		_, err := runStackCmd(t, makeRBACCtx(t, cfg), "stack", "cp", "myapp", "web:file", "-")
		require.ErrorContains(t, err, "permission denied: invoke stack/myapp")
	}
}
