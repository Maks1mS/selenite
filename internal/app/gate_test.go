// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"altlinux.space/alt-atomic/selenite/internal/diskguard"
)

func TestAutostartCondition(t *testing.T) {
	g := diskguard.New()
	g.StateDir = t.TempDir()
	sample := diskguard.Sample{TotalBytes: 40 << 30, AvailBytes: 4 << 30}
	g.Sample = func() (diskguard.Sample, error) { return sample, nil }
	require.NoError(t, checkAutostart(g))
	requireExit := func(code int) {
		t.Helper()
		exit := checkAutostart(g)
		require.NotNil(t, exit)
		require.Equal(t, code, exit.ExitCode())
	}

	sample.AvailBytes--
	requireExit(255)
	sample.AvailBytes++
	sample.TotalInodes, sample.FreeInodes = 1000, 99
	requireExit(255)
	sample.FreeInodes = 100
	require.NoError(t, checkAutostart(g))

	state := filepath.Join(g.StateDir, "state.json")
	require.NoError(t, os.WriteFile(state, []byte(`{"emergency":true}`), 0o600))
	requireExit(1)
	require.NoError(t, os.WriteFile(state, []byte(`{"phase":"emergency"}`), 0o600))
	requireExit(1)
	require.NoError(t, os.WriteFile(state, []byte("{"), 0o600))
	requireExit(1)
	require.NoError(t, os.Remove(state))
	g.Sample = func() (diskguard.Sample, error) { return diskguard.Sample{}, errors.New("statfs") }
	requireExit(255)
	require.NoError(t, os.WriteFile(filepath.Join(g.StateDir, "emergency"), nil, 0o600))
	requireExit(1)
}
