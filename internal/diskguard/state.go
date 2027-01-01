// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package diskguard

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/renameio/v2"
)

var errCorruptState = errors.New("parse state")

type State struct {
	Phase                 Phase    `json:"phase"`
	ManualReleaseRequired bool     `json:"manual_release_required"`
	RebootRequested       bool     `json:"reboot_requested"`
	PendingRestart        []string `json:"pending_restart,omitempty"`

	LastEmergencyAt time.Time `json:"last_emergency_at,omitzero"`
	LastRecoveryAt  time.Time `json:"last_recovery_at,omitzero"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type storedState struct {
	State
	Emergency        bool     `json:"emergency"`
	StoppedWorkloads []string `json:"stopped_workloads,omitempty"`
}

func (g *Guard) statePath() string        { return filepath.Join(g.StateDir, "state.json") }
func (g *Guard) emergencyPath() string    { return filepath.Join(g.StateDir, "emergency") }
func (g *Guard) rebootMarkerPath() string { return filepath.Join(g.StateDir, "reboot-requested") }

func (g *Guard) loadState() (State, error) {
	var st storedState
	//gosec:disable G304 -- path is built from the configured StateDir
	b, err := os.ReadFile(g.statePath())
	if err == nil {
		if err := json.Unmarshal(b, &st); err != nil {
			return State{}, fmt.Errorf("%w: %w", errCorruptState, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return State{}, fmt.Errorf("load state: %w", err)
	}

	if len(st.StoppedWorkloads) > 0 {
		st.PendingRestart = mergeNames(st.PendingRestart, st.StoppedWorkloads)
	}
	if st.Emergency || st.Phase == PhaseEmergency || fileExists(g.emergencyPath()) {
		// A crash may leave only the marker or an incomplete emergency record.
		st.Phase = PhaseEmergency
		st.ManualReleaseRequired = st.ManualReleaseRequired || !st.Emergency
	} else if st.Phase == "" {
		st.Phase = PhaseNormal
	}
	st.RebootRequested = st.RebootRequested || fileExists(g.rebootMarkerPath())
	return st.State, nil
}

func (g *Guard) saveState(st State) error {
	st.UpdatedAt = g.Now()
	b, err := json.Marshal(storedState{State: st, Emergency: st.Phase == PhaseEmergency})
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	if err := writeFileAtomic(g.statePath(), b); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	return nil
}

func (g *Guard) setEmergencyMarker(present bool) error {
	if present && fileExists(g.emergencyPath()) {
		return nil
	}
	return setMarker(g.emergencyPath(), "emergency", present)
}

func (g *Guard) setRebootMarker(present bool) error {
	return setMarker(g.rebootMarkerPath(), "reboot", present)
}

func setMarker(path, name string, present bool) error {
	if present {
		return writeFileAtomic(path, []byte("selenite disk guard: "+name+"\n"))
	}
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("remove %s marker: %w", name, err)
	}
	return syncDir(filepath.Dir(path))
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil { //gosec:disable G301 -- the boot gate runs as the Podman user
		return fmt.Errorf("create state dir: %w", err)
	}
	if err := renameio.WriteFile(path, data, 0o644, renameio.WithTempDir(dir), renameio.IgnoreUmask()); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return syncDir(dir)
}

func syncDir(dir string) error {
	//gosec:disable G304 -- path is built from the configured StateDir
	f, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	defer func() { _ = f.Close() }()
	if err := f.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", dir, err)
	}
	return nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
