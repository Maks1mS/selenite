// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package diskguard

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	giB = 1 << 30
	miB = 1 << 20
)

func TestWarningThreshold(t *testing.T) {
	require.Equal(t, uint64(256*miB), WarningThreshold(0))
	require.Equal(t, uint64(256*miB), WarningThreshold(1*giB))
	require.Equal(t, uint64(256*miB), WarningThreshold(2*giB))
	require.Equal(t, uint64(1*giB), WarningThreshold(10*giB))
	require.Equal(t, uint64(4*giB), WarningThreshold(40*giB))
	require.Equal(t, uint64(10*giB), WarningThreshold(2*1024*giB))
}

func TestEmergencyThreshold(t *testing.T) {
	require.Equal(t, uint64(128*miB), EmergencyThreshold(0))
	require.Equal(t, uint64(128*miB), EmergencyThreshold(1*giB))
	require.Equal(t, uint64(128*miB), EmergencyThreshold(2*giB))
	require.Equal(t, uint64(512*miB), EmergencyThreshold(10*giB))
	require.Equal(t, uint64(2*giB), EmergencyThreshold(40*giB))
	require.Equal(t, uint64(5*giB), EmergencyThreshold(2*1024*giB))
}

func TestBallastSize(t *testing.T) {
	require.Equal(t, uint64(64*miB), BallastSize(0))
	require.Equal(t, uint64(64*miB), BallastSize(10*giB))
	require.Equal(t, uint64(40*giB/400), BallastSize(40*giB))
	require.Equal(t, uint64(256*miB), BallastSize(2*1024*giB))
}

func TestLevelFor(t *testing.T) {
	const total = 40 * giB
	for _, tc := range []struct {
		name          string
		avail, inodes uint64
		want          Phase
	}{
		{"normal", 10 * giB, 1000, PhaseNormal},
		{"warning boundary", 4 * giB, 100, PhaseNormal},
		{"warning", 3 * giB, 900, PhaseWarning},
		{"emergency boundary", 2 * giB, 50, PhaseWarning},
		{"inode warning", 10 * giB, 99, PhaseWarning},
		{"inode emergency", 10 * giB, 49, PhaseEmergency},
		{"space worse", 1 * giB, 99, PhaseEmergency},
		{"inodes worse", 3 * giB, 49, PhaseEmergency},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := Sample{TotalBytes: total, AvailBytes: tc.avail, TotalInodes: 1000, FreeInodes: tc.inodes}
			require.Equal(t, tc.want, LevelFor(s))
		})
	}
	require.Equal(t, PhaseNormal, LevelFor(Sample{TotalBytes: total, AvailBytes: 10 * giB}), "no inode data")
}
