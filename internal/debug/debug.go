// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package debug

import (
	"context"

	"charm.land/ssh"

	"altlinux.space/alt-atomic/selenite/internal/sshpty"
)

const HelperBin = "/usr/libexec/selenite-controller/debug-helper"

func Run(ctx context.Context, sess ssh.Session, image string, args []string) error {
	//nolint:wrapcheck // sshpty.Run wraps its errors; wrapping again would change the messages
	return sshpty.Run(ctx, sess, HelperBin, append([]string{image}, args...)...)
}
