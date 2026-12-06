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
