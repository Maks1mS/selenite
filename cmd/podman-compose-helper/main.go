// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"os"
	"strings"
	"syscall"

	"altlinux.space/alt-atomic/selenite/internal/cmdutils"
	"altlinux.space/alt-atomic/selenite/internal/compose"
	"altlinux.space/alt-atomic/selenite/internal/privdrop"
)

const (
	podmanCompose = "/usr/bin/podman-compose"
)

var allowedSubcommands = map[string]struct{}{
	"up":   {},
	"down": {},
	"ps":   {},
	"logs": {},
	"pull": {},
	"exec": {},
	"cp":   {},
}

func main() {
	if len(os.Args) < 3 {
		cmdutils.Fatal("usage: selenite-podman-executor <stack-path> <subcommand> [args...]\n")
	}

	stackPath := os.Args[1]
	subcommand := os.Args[2]
	extra := os.Args[3:]

	if !strings.HasPrefix(stackPath, compose.BaseStackDir+"/") {
		cmdutils.Fatal("invalid stack path: %s\n", stackPath)
	}

	if _, has := allowedSubcommands[subcommand]; !has {
		cmdutils.Fatal("unknown subcommand: %s\n", subcommand)
	}

	if subcommand == "cp" {
		if err := compose.ValidateCopyArgs(extra); err != nil {
			cmdutils.Fatal("%v\n", err)
		}
	}

	u, err := privdrop.ToUser(privdrop.PodmanExecutorUser)
	if err != nil {
		cmdutils.Fatal("%v\n", err)
	}

	if err := os.Chdir(stackPath); err != nil {
		cmdutils.Fatal("chdir %s: %v\n", stackPath, err)
	}

	env := setEnv(privdrop.BuildEnv(u),
		// without this, 'logs -f' output never reaches the client.
		"PYTHONUNBUFFERED", "1",
	)

	args := composeArgs(subcommand, extra, os.Getenv("TERM"))
	if err := syscall.Exec(podmanCompose, args, env); err != nil { //nolint:gosec // podmanCompose is a const, subcommand is allow-listed
		cmdutils.Fatal("exec: %v\n", err)
	}
}

func composeArgs(subcommand string, extra []string, term string) []string {
	args := []string{"podman-compose", subcommand}
	if subcommand == "exec" && term != "" {
		args = append(args, "--env", "TERM="+term)
	}
	return append(args, extra...)
}

// setEnv returns env with key set to value, replacing any existing entry.
func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	result := make([]string, 0, len(env)+1)
	for _, e := range env {
		if !strings.HasPrefix(e, prefix) {
			result = append(result, e)
		}
	}
	return append(result, prefix+value)
}
