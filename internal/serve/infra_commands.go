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
	"altlinux.space/alt-atomic/selenite/internal/infra/volume"
)

func infraCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "infra",
		Usage: tr.Get("Manage secrets, volumes, networks and images"),
		Commands: []*cli.Command{
			secretCommand(tr),
			volumeCommand(tr),
			networkCommand(tr),
			imageCommand(tr),
		},
	}
}

func errVolumeNameRequired(tr *i18n.Translator) error {
	return errors.New(tr.Get("volume name required"))
}

func requireVolumeName(tr *i18n.Translator) cli.BeforeFunc {
	return func(ctx context.Context, c *cli.Command) (context.Context, error) {
		if c.NArg() == 0 {
			return ctx, errVolumeNameRequired(tr)
		}
		return ctx, nil
	}
}

func volumeCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "volume",
		Usage: tr.Get("Manage podman volumes"),
		Commands: []*cli.Command{
			volumeListCommand(tr),
			volumeExportCommand(tr),
			volumeImportCommand(tr),
			volumePruneCommand(tr),
		},
	}
}

func volumeListCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   tr.Get("List volumes"),
		Aliases: []string{"ls"},
		Before:  requirePermission(tr, "infra/volume", access.ListVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return volume.New().List(ctx, c.Writer)
		},
	}
}

func volumeExportCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "export",
		Usage:     tr.Get("Export a volume to stdout as a zstd stream"),
		ArgsUsage: "<name>",
		Before: beforeChecks(
			requireVolumeName(tr),
			requirePermission(tr, "infra/volume/{0}/data", access.GetVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return volume.New().Export(ctx, c.Args().First(), c.Writer)
		},
	}
}

func volumeImportCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:        "import",
		Usage:       tr.Get("Import a volume from a zstd stream on stdin"),
		ArgsUsage:   "<name>",
		Description: tr.Get("Creates the volume if it does not exist."),
		Before: beforeChecks(
			requireVolumeName(tr),
			requirePermission(tr, "infra/volume/{0}/data", access.UpdateVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return volume.New().Import(ctx, c.Args().First(), c.Reader)
		},
	}
}

func volumePruneCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "prune",
		Usage: tr.Get("Remove all unused volumes"),
		Before: beforeChecks(
			requirePermission(tr, "infra/volume", access.DeleteVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return volume.New().Prune(ctx, c.Writer)
		},
	}
}
