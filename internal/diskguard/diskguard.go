// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package diskguard monitors /var and stops workloads before the host runs out of space.
package diskguard

import "fmt"

type Phase string

const (
	PhaseNormal    Phase = "normal"
	PhaseWarning   Phase = "warning"
	PhaseEmergency Phase = "emergency"
)

const (
	warnDiv      = 10
	emergencyDiv = 20
	ballastDiv   = 400

	warnMin      = 256 << 20
	warnMax      = 10 << 30
	emergencyMin = 128 << 20
	emergencyMax = 5 << 30
	ballastMin   = 64 << 20
	ballastMax   = 256 << 20
)

// WarningThreshold also sets the minimum free space required for recovery.
func WarningThreshold(total uint64) uint64 {
	return min(max(total/warnDiv, warnMin), warnMax)
}

func EmergencyThreshold(total uint64) uint64 {
	return min(max(total/emergencyDiv, emergencyMin), emergencyMax)
}

func BallastSize(total uint64) uint64 {
	return min(max(total/ballastDiv, ballastMin), ballastMax)
}

type Sample struct {
	TotalBytes  uint64
	AvailBytes  uint64
	TotalInodes uint64
	FreeInodes  uint64
}

func LevelFor(s Sample) Phase {
	if s.AvailBytes < EmergencyThreshold(s.TotalBytes) || s.FreeInodes*emergencyDiv < s.TotalInodes {
		return PhaseEmergency
	}
	if s.AvailBytes < WarningThreshold(s.TotalBytes) || s.FreeInodes*warnDiv < s.TotalInodes {
		return PhaseWarning
	}
	return PhaseNormal
}

type Op string

const (
	OpWorkloadStart Op = "workload start"
	OpImageWrite    Op = "image write"
	OpSystemUpdate  Op = "system update"
	OpConfigChange  Op = "config change"
)

type Status struct {
	Phase                 Phase
	ManualReleaseRequired bool
	ReserveRemainingBytes uint64
	ReserveTotalBytes     uint64
}

func blockedError(op Op) error {
	return fmt.Errorf("disk pressure emergency: %s is blocked until free space recovers or an operator runs 'machine recover'", op)
}
