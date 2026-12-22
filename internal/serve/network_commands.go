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
	"altlinux.space/alt-atomic/selenite/internal/infra/network"
)

func errNetworkNameRequired(tr *i18n.Translator) error {
	return errors.New(tr.Get("network name required"))
}

func requireNetworkName(tr *i18n.Translator) cli.BeforeFunc {
	return func(ctx context.Context, c *cli.Command) (context.Context, error) {
		if c.NArg() == 0 {
			return ctx, errNetworkNameRequired(tr)
		}
		return ctx, nil
	}
}

func networkCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "network",
		Usage: tr.Get("Manage podman networks"),
		Commands: []*cli.Command{
			networkListCommand(tr),
			networkCreateCommand(tr),
			networkRemoveCommand(tr),
			networkInspectCommand(tr),
			networkPruneCommand(tr),
		},
	}
}

func networkListCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   tr.Get("List networks"),
		Aliases: []string{"ls"},
		Before:  requirePermission(tr, "infra/network", access.ListVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return network.New().List(ctx, c.Writer)
		},
	}
}

func networkCreateCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "create",
		Usage:     tr.Get("Create a network"),
		ArgsUsage: "<name>",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "driver",
				Aliases: []string{"d"},
				Usage:   tr.Get("Driver to manage the network"),
			},
			&cli.StringFlag{
				Name:  "subnet",
				Usage: tr.Get("Subnet in CIDR format"),
			},
			&cli.StringFlag{
				Name:  "gateway",
				Usage: tr.Get("Gateway for the subnet"),
			},
			&cli.BoolFlag{
				Name:  "internal",
				Usage: tr.Get("Restrict external access from this network"),
			},
			&cli.BoolFlag{
				Name:  "ipv6",
				Usage: tr.Get("Enable IPv6 networking"),
			},
		},
		Before: beforeChecks(
			requireNetworkName(tr),
			requirePermission(tr, "infra/network/{0}", access.CreateVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			opts := network.CreateOptions{
				Driver:   c.String("driver"),
				Subnet:   c.String("subnet"),
				Gateway:  c.String("gateway"),
				Internal: c.Bool("internal"),
				IPv6:     c.Bool("ipv6"),
			}
			return network.New().Create(ctx, c.Args().First(), opts, c.Writer)
		},
	}
}

func networkRemoveCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "remove",
		Usage:     tr.Get("Remove a network"),
		ArgsUsage: "<name>",
		Aliases:   []string{"rm"},
		Before: beforeChecks(
			requireNetworkName(tr),
			requirePermission(tr, "infra/network/{0}", access.DeleteVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() == 0 {
				return errNetworkNameRequired(tr)
			}
			return network.New().Rm(ctx, c.Args().First(), c.Writer)
		},
	}
}

func networkInspectCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "inspect",
		Usage:     tr.Get("Inspect a network"),
		ArgsUsage: "<name>",
		Before: beforeChecks(
			requireNetworkName(tr),
			requirePermission(tr, "infra/network/{0}", access.GetVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() == 0 {
				return errNetworkNameRequired(tr)
			}
			return network.New().Inspect(ctx, c.Args().First(), c.Writer)
		},
	}
}

func networkPruneCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "prune",
		Usage: tr.Get("Remove all unused networks"),
		Before: beforeChecks(
			requirePermission(tr, "infra/network", access.DeleteVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return network.New().Prune(ctx, c.Writer)
		},
	}
}
