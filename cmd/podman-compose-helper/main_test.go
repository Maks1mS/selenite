// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSetEnv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  []string
		want []string
	}{
		{
			name: "append when missing",
			env:  []string{"PATH=/bin", "HOME=/home/u"},
			want: []string{"PATH=/bin", "HOME=/home/u", "PYTHONUNBUFFERED=1"},
		},
		{
			name: "replace existing entries",
			env:  []string{"PYTHONUNBUFFERED=0", "PATH=/bin", "PYTHONUNBUFFERED="},
			want: []string{"PATH=/bin", "PYTHONUNBUFFERED=1"},
		},
		{
			name: "does not match key prefixes",
			env:  []string{"PYTHONUNBUFFERED_EXTRA=0"},
			want: []string{"PYTHONUNBUFFERED_EXTRA=0", "PYTHONUNBUFFERED=1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := setEnv(tt.env, "PYTHONUNBUFFERED", "1")
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestExecIsAllowed(t *testing.T) {
	t.Parallel()

	_, ok := allowedSubcommands["exec"]
	assert.True(t, ok)
}

func TestComposeArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		subcommand string
		extra      []string
		term       string
		want       []string
	}{
		{
			name:       "up is unchanged",
			subcommand: "up",
			extra:      []string{"-d"},
			want:       []string{"podman-compose", "up", "-d"},
		},
		{
			name:       "exec passes TERM into the container",
			subcommand: "exec",
			extra:      []string{"-T", "web", "sh", "-c", "echo hi"},
			term:       "xterm-256color",
			want:       []string{"podman-compose", "exec", "--env", "TERM=xterm-256color", "-T", "web", "sh", "-c", "echo hi"},
		},
		{
			name:       "exec without TERM keeps arguments",
			subcommand: "exec",
			extra:      []string{"web", "ls", "-la"},
			want:       []string{"podman-compose", "exec", "web", "ls", "-la"},
		},
		{
			name:       "TERM is ignored for other subcommands",
			subcommand: "logs",
			extra:      []string{"-f"},
			term:       "xterm",
			want:       []string{"podman-compose", "logs", "-f"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := composeArgs(tt.subcommand, tt.extra, tt.term)
			assert.Equal(t, tt.want, got)
		})
	}
}
