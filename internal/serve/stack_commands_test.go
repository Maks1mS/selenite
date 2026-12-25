// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package serve

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"altlinux.space/alt-atomic/selenite/internal/executil"
	v1 "altlinux.space/alt-atomic/selenite/internal/machine/config/v1"
)

func runStackCmd(t *testing.T, ctx context.Context, args ...string) error {
	t.Helper()
	t.Setenv("LC_ALL", "C")
	app := AppCmd(nil)
	setWritersRecursive(app, io.Discard)
	if err := app.Run(ctx, append([]string{""}, args...)); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	return nil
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
			err := runStackCmd(t, ctx, tt.args...)
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestStackExecRequiresInvokePermission(t *testing.T) {
	t.Run("denied without permission", func(t *testing.T) {
		ctx := makeRBACCtx(t, v1.AccessConfig{
			Users: []v1.User{{Name: testUser, Roles: []string{}}},
		})
		err := runStackCmd(t, ctx, "stack", "exec", "myapp", "web", "true")
		require.ErrorContains(t, err, "permission denied: invoke stack/myapp")
	})

	t.Run("denied for another stack", func(t *testing.T) {
		ctx := makeRBACCtx(t, stackExecPermCfg("stack/other", "invoke"))
		err := runStackCmd(t, ctx, "stack", "exec", "myapp", "web", "true")
		require.ErrorContains(t, err, "permission denied: invoke stack/myapp")
	})

	t.Run("denied for another verb", func(t *testing.T) {
		ctx := makeRBACCtx(t, stackExecPermCfg("stack/myapp", "get"))
		err := runStackCmd(t, ctx, "stack", "exec", "myapp", "web", "true")
		require.ErrorContains(t, err, "permission denied: invoke stack/myapp")
	})

	t.Run("allowed with exact permission", func(t *testing.T) {
		ctx := makeRBACCtx(t, stackExecPermCfg("stack/myapp", "invoke"))
		err := runStackCmd(t, ctx, "stack", "exec", "myapp", "web", "true")
		// The helper may be missing even when access is granted.
		require.Error(t, err)
		require.NotContains(t, err.Error(), "permission denied")
	})
}

func TestStackExecPassesCommandFlagsThrough(t *testing.T) {
	ctx := makeRBACCtx(t, stackExecPermCfg("stack/myapp", "invoke"))
	err := runStackCmd(t, ctx,
		"stack", "exec", "-u", "0", "-w", "/tmp", "myapp", "web", "ls", "-la", "--color=auto", "-e", "x")

	require.Error(t, err)
	require.ErrorContains(t, err, "podman-compose-helper")
	require.NotContains(t, err.Error(), "permission denied")
}

func TestHelpDescribesStackExec(t *testing.T) {
	out := runHelp(t, "help", "stack", "exec")

	require.Contains(t, out, "ssh <server> stack exec [options] <name> <service> <command> [args...]")
	require.Contains(t, out, "Run a command in a service container")
	require.Contains(t, out, "Requires the 'invoke' permission on 'stack/<name>'.")
	require.Contains(t, out, "EXAMPLES:\n   ssh -t server stack exec myapp web sh")
	require.NotContains(t, out, "```")
}

func TestStackExecHelpIsTranslated(t *testing.T) {
	out := runHelpLang(t, "ru_RU.UTF-8", "help", "stack", "exec")

	require.Contains(t, out, "ПРИМЕРЫ:")
	require.Contains(t, out, "Запустить команду в контейнере сервиса")
	require.Contains(t, out, "права 'invoke' для 'stack/<name>'")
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
