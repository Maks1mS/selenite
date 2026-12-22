// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package serve

import (
	"context"
	"errors"

	"github.com/urfave/cli/v3"

	"altlinux.space/alt-atomic/selenite/internal/access"
	"altlinux.space/alt-atomic/selenite/internal/i18n"
	"altlinux.space/alt-atomic/selenite/internal/infra/secrets"
)

func errSecretNameRequired(tr *i18n.Translator) error {
	return errors.New(tr.Get("secret name required"))
}

func secretCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "secret",
		Usage: tr.Get("Manage podman secrets"),
		Commands: []*cli.Command{
			secretCreateCommand(tr),
			secretListCommand(tr),
			secretRemoveCommand(tr),
		},
	}
}

func requireSecretName(tr *i18n.Translator) cli.BeforeFunc {
	return func(ctx context.Context, c *cli.Command) (context.Context, error) {
		if c.NArg() == 0 {
			return ctx, errSecretNameRequired(tr)
		}
		return ctx, nil
	}
}

func secretCreateCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "create",
		Usage:     tr.Get("Create a secret from stdin"),
		ArgsUsage: "<name>",
		Before: beforeChecks(
			requireSecretName(tr),
			requirePermission(tr, "infra/secret/{0}", access.CreateVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return secrets.New().Create(ctx, c.Args().First(), c.Reader, c.Writer)
		},
	}
}

func secretRemoveCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "remove",
		Usage:     tr.Get("Remove a secret"),
		ArgsUsage: "<name>",
		Aliases:   []string{"rm"},
		Before: beforeChecks(
			requireSecretName(tr),
			requirePermission(tr, "infra/secret/{0}", access.DeleteVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() == 0 {
				return errSecretNameRequired(tr)
			}
			return secrets.New().Rm(ctx, c.Args().First(), c.Writer)
		},
	}
}

func secretListCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   tr.Get("List secrets"),
		Aliases: []string{"ls"},
		Before:  requirePermission(tr, "infra/secret", access.ListVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return secrets.New().List(ctx, c.Writer)
		},
	}
}
