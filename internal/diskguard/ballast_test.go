// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package diskguard

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func testBallast(t *testing.T) *Ballast {
	t.Helper()
	return &Ballast{
		Dir:    t.TempDir(),
		SizeOf: func(uint64) uint64 { return 4096 },
	}
}

func (b *Ballast) Allocated() []int {
	var out []int
	for index := 1; index <= ballastCount; index++ {
		if fileExists(b.path(index)) {
			out = append(out, index)
		}
	}
	return out
}

func fileBlocks(t *testing.T, path string) int64 {
	t.Helper()
	var st syscall.Stat_t
	require.NoError(t, syscall.Stat(path, &st))
	return st.Blocks
}

func TestBallastRestoreAllocatesPhysicalFiles(t *testing.T) {
	b := testBallast(t)
	require.NoError(t, b.Restore(healthyTestSample))

	for index := 1; index <= ballastCount; index++ {
		path := b.path(index)
		info, err := os.Stat(path)
		require.NoError(t, err, "ballast %d", index)
		require.Equal(t, int64(4096), info.Size(), "ballast %d", index)
		require.GreaterOrEqual(t, fileBlocks(t, path)*512, int64(4096),
			"ballast %d must be physically allocated", index)
	}
}

func TestBallastSizingRule(t *testing.T) {
	b := &Ballast{Dir: t.TempDir()}
	require.Equal(t, BallastSize(40*giB), b.sizeOf(40*giB), "default sizing rule")

	custom := &Ballast{Dir: t.TempDir(), SizeOf: func(uint64) uint64 { return 7 }}
	require.Equal(t, uint64(7), custom.sizeOf(40*giB), "custom sizing rule")
}

func TestBallastRestoreLeavesCompleteFilesAlone(t *testing.T) {
	b := testBallast(t)
	require.NoError(t, b.Restore(healthyTestSample))
	stamp := time.Unix(100, 0)
	require.NoError(t, os.Chtimes(b.path(1), stamp, stamp))
	require.NoError(t, b.Restore(healthyTestSample))
	info, err := os.Stat(b.path(1))
	require.NoError(t, err)
	require.True(t, info.ModTime().Equal(stamp))
}

func TestBallastRestoreResizes(t *testing.T) {
	size := uint64(4096)
	b := &Ballast{
		Dir:    t.TempDir(),
		SizeOf: func(uint64) uint64 { return size },
	}
	require.NoError(t, b.Restore(healthyTestSample))

	size = 8192
	require.NoError(t, b.Restore(healthyTestSample))
	for index := 1; index <= ballastCount; index++ {
		info, err := os.Stat(b.path(index))
		require.NoError(t, err)
		require.Equal(t, int64(8192), info.Size(), "ballast %d", index)
	}

	size = 2048
	require.NoError(t, b.Restore(healthyTestSample))
	info, err := os.Stat(b.path(1))
	require.NoError(t, err)
	require.Equal(t, int64(2048), info.Size())
}

func TestBallastRestoreReverseReserveFirst(t *testing.T) {
	b := testBallast(t)
	for index := 1; index <= ballastCount; index++ {
		dir := b.path(index)
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "x"), 0o750))
	}

	err := b.Restore(healthyTestSample)
	require.Error(t, err)
	require.Less(t,
		strings.Index(err.Error(), "restore ballast 4"),
		strings.Index(err.Error(), "restore ballast 3"),
		"restore must run in reverse order (reserve first)")
	require.Less(t,
		strings.Index(err.Error(), "restore ballast 2"),
		strings.Index(err.Error(), "restore ballast 1"))
}

func TestBallastReserve(t *testing.T) {
	b := testBallast(t)
	require.NoError(t, b.Restore(healthyTestSample))

	remaining, capacity := b.Reserve(40 * giB)
	require.Equal(t, uint64(4*4096), capacity)
	require.Equal(t, uint64(4*4096), remaining)

	require.NoError(t, os.Remove(b.path(4)))
	remaining, capacity = b.Reserve(40 * giB)
	require.Equal(t, uint64(4*4096), capacity)
	require.Equal(t, uint64(3*4096), remaining)
}

func TestZeroFillExtendsExistingBallast(t *testing.T) {
	const size = 100_001 // Multiple writes and a partial final block.
	f, err := os.CreateTemp(t.TempDir(), "ballast")
	require.NoError(t, err)
	defer func() { require.NoError(t, f.Close()) }()
	_, err = f.WriteAt([]byte(strings.Repeat("x", 4096)), 0)
	require.NoError(t, err)
	require.NoError(t, zeroFill(f, size))
	require.NoError(t, f.Sync())
	data, err := os.ReadFile(f.Name())
	require.NoError(t, err)
	require.Len(t, data, size)
	require.Equal(t, strings.Repeat("x", 4096), string(data[:4096]))
	require.Equal(t, make([]byte, size-4096), data[4096:])
	require.GreaterOrEqual(t, fileBlocks(t, f.Name())*512, int64(size))
}

func TestZeroFillRepairsSparseBallast(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "ballast")
	require.NoError(t, err)
	defer func() { require.NoError(t, f.Close()) }()
	require.NoError(t, f.Truncate(8192))
	require.Zero(t, fileBlocks(t, f.Name()))
	require.NoError(t, zeroFill(f, 8192))
	require.NoError(t, f.Sync())
	require.GreaterOrEqual(t, fileBlocks(t, f.Name())*512, int64(8192))
}
