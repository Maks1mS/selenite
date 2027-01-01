// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package diskguard

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"syscall"

	"charm.land/log/v2"
)

const ballastCount = 4

type Ballast struct {
	Dir    string
	SizeOf func(total uint64) uint64
}

func (b *Ballast) sizeOf(total uint64) uint64 {
	if b.SizeOf != nil {
		return b.SizeOf(total)
	}
	return BallastSize(total)
}

func (b *Ballast) path(index int) string {
	return filepath.Join(b.Dir, fmt.Sprintf("%d", index))
}

// Listing or saving workloads may have used earlier files. Leave the last
// one for debug sessions and early boot recovery.
func (b *Ballast) releaseNext() bool {
	for index := 1; index < ballastCount; index++ {
		if b.release(index) {
			return true
		}
	}
	return false
}

func (b *Ballast) release(index int) bool {
	err := os.Remove(b.path(index))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Warn("disk guard: release ballast", "index", index, "err", err)
	}
	return err == nil
}

// Restore checks headroom before allocating any files, starting with the
// debug reserve. A complete reserve requires no writes on monitor ticks.
func (b *Ballast) Restore(s Sample) error {
	indexes, need := b.missing(s.TotalBytes)
	if LevelFor(s) != PhaseNormal || s.AvailBytes < need+WarningThreshold(s.TotalBytes) {
		return ErrNoHeadroom
	}
	if len(indexes) == 0 {
		return nil
	}
	if err := os.MkdirAll(b.Dir, 0o755); err != nil { //gosec:disable G301 -- expected
		return fmt.Errorf("create ballast dir: %w", err)
	}
	size := b.sizeOf(s.TotalBytes)
	var errs []error
	for _, index := range indexes {
		if err := allocFile(b.path(index), size); err != nil {
			errs = append(errs, fmt.Errorf("restore ballast %d: %w", index, err))
		}
	}
	return errors.Join(errs...)
}

// Linux reports st_blocks in 512-byte units. An interrupted allocation can
// leave a short file or a file with holes even at the expected length.
func backedBytes(st *syscall.Stat_t) int64 {
	return min(st.Size, st.Blocks*512)
}

func (b *Ballast) missing(total uint64) (indexes []int, need uint64) {
	size := b.sizeOf(total)
	for index := ballastCount; index >= 1; index-- {
		var st syscall.Stat_t
		var held uint64
		if err := syscall.Lstat(b.path(index), &st); err == nil && st.Mode&syscall.S_IFMT == syscall.S_IFREG {
			held = uint64(max(0, backedBytes(&st)))
		}
		if held < size || uint64(max(0, st.Size)) > size {
			indexes = append(indexes, index)
			need += size - min(held, size)
		}
	}
	return indexes, need
}

// Reserve reports the space still held by the ballast files and the size of
// the full reserve.
func (b *Ballast) Reserve(total uint64) (remaining, capacity uint64) {
	capacity = b.sizeOf(total) * ballastCount
	_, need := b.missing(total)
	return capacity - need, capacity
}

// A sparse file would free no space on deletion.
func allocFile(path string, size uint64) error {
	if size > math.MaxInt64 {
		return fmt.Errorf("allocate %s: size %d out of range", path, size)
	}
	//gosec:disable G304 -- path is built from the configured ballast directory
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600) //gosec:disable G306 -- expected
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	length := int64(size) //nolint:gosec // G115: size is bounded above
	if err := syscall.Fallocate(int(f.Fd()), 0, 0, length); err != nil {
		if err := zeroFill(f, length); err != nil {
			return fmt.Errorf("allocate %s: %w", path, err)
		}
	}
	if err := f.Truncate(length); err != nil {
		return fmt.Errorf("size %s: %w", path, err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", path, err)
	}
	return nil
}

func zeroFill(f *os.File, size int64) error {
	var st syscall.Stat_t
	if err := syscall.Fstat(int(f.Fd()), &st); err != nil {
		return fmt.Errorf("stat: %w", err)
	}
	start := st.Size
	if backedBytes(&st) < start {
		start = 0 // Fill holes in the existing ballast too.
	}
	var zeros [32 << 10]byte
	for start < size {
		n, err := f.WriteAt(zeros[:min(int64(len(zeros)), size-start)], start)
		if err != nil {
			return fmt.Errorf("write: %w", err)
		}
		start += int64(n)
	}
	return nil
}
