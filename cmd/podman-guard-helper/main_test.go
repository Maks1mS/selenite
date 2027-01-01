// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStopAllTimeout(t *testing.T) {
	args, ok := podmanArgs([]string{"stop-all"})
	require.True(t, ok)
	require.Equal(t, []string{"stop", "--all", "--timeout", "10"}, args)
}

func TestStartOneContainer(t *testing.T) {
	args, ok := podmanArgs([]string{"start", "my-stack_test_1"})
	require.True(t, ok)
	require.Equal(t, []string{"start", "my-stack_test_1"}, args)

	_, ok = podmanArgs([]string{"start", "bad;rm -rf /"})
	require.False(t, ok, "container names must be validated")
	_, ok = podmanArgs([]string{"start", "-a"})
	require.False(t, ok)
	_, ok = podmanArgs([]string{"start"})
	require.False(t, ok)
}

func TestSubcommandsAreAllowListed(t *testing.T) {
	require.Contains(t, fixedSubcommands, "kill-all")
	require.Contains(t, fixedSubcommands, "list-running")
	require.Contains(t, fixedSubcommands, "list-all")
	require.Len(t, fixedSubcommands, 4)

	_, ok := podmanArgs([]string{"rm"})
	require.False(t, ok)
	_, ok = podmanArgs([]string{"stop", "--all"})
	require.False(t, ok)
}
