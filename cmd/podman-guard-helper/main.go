// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"os"
	"regexp"
	"syscall"

	"altlinux.space/alt-atomic/selenite/internal/cmdutils"
	"altlinux.space/alt-atomic/selenite/internal/privdrop"
)

const (
	podmanBin = "/usr/bin/podman"
)

const containerFormat = "{{.Names}}\t{{.Label \"com.docker.compose.project\"}}\t" +
	"{{.Label \"com.docker.compose.service\"}}\t{{.Label \"com.docker.compose.project.working_dir\"}}"

var fixedSubcommands = map[string][]string{
	"stop-all":     {"stop", "--all", "--timeout", "10"},
	"kill-all":     {"kill", "--all"},
	"list-running": {"ps", "--filter", "status=running", "--format", "{{.Names}}"},
	"list-all":     {"ps", "-a", "--format", containerFormat},
}

var containerNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func podmanArgs(args []string) ([]string, bool) {
	if len(args) == 1 {
		fixed, ok := fixedSubcommands[args[0]]
		return fixed, ok
	}
	if len(args) == 2 && args[0] == "start" {
		name := args[1]
		if !containerNameRe.MatchString(name) {
			return nil, false
		}
		return []string{"start", name}, true
	}
	return nil, false
}

func main() {
	if len(os.Args) < 2 {
		cmdutils.Fatal("usage: podman-guard-helper <stop-all|kill-all|list-running|list-all|start <container>>\n")
	}

	args, ok := podmanArgs(os.Args[1:])
	if !ok {
		cmdutils.Fatal("unknown subcommand: %v\n", os.Args[1:])
	}

	u, err := privdrop.ToUser(privdrop.PodmanExecutorUser)
	if err != nil {
		cmdutils.Fatal("%v\n", err)
	}

	argv := append([]string{"podman"}, args...)
	if err := syscall.Exec(podmanBin, argv, privdrop.BuildEnv(u)); err != nil { //nolint:gosec // podmanBin is a const, the arguments are allow-listed
		cmdutils.Fatal("exec: %v\n", err)
	}
}
