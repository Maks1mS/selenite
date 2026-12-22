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
	"altlinux.space/alt-atomic/selenite/internal/infra/image"
)

func imageCommand(tr *i18n.Translator) *cli.Command {
	cmd := &cli.Command{
		Name:  "image",
		Usage: tr.Get("Manage container images"),
		Commands: []*cli.Command{
			imageLoadCommand(tr),
			imageListCommand(tr),
			imageRemoveCommand(tr),
			imagePruneCommand(tr),
		},
	}
	return cmd
}

func errImageNameRequired(tr *i18n.Translator) error {
	return errors.New(tr.Get("image name required"))
}

func requireImageName(tr *i18n.Translator) cli.BeforeFunc {
	return func(ctx context.Context, c *cli.Command) (context.Context, error) {
		if c.NArg() == 0 {
			return ctx, errImageNameRequired(tr)
		}
		return ctx, nil
	}
}

func imageLoadCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "load",
		Usage: tr.Get("Load a container image from an image archive on stdin"),
		Description: tr.Get("Reads an image archive produced by 'docker save' or 'podman save' " +
			"(gzip-compressed archives are supported) from stdin and loads it into the " +
			"local image storage."),
		Before: requirePermission(tr, "infra/image", access.CreateVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return image.New().Load(ctx, c.Reader, c.Writer)
		},
	}
}

func imageListCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:   "list",
		Usage:  tr.Get("List container images"),
		Before: requirePermission(tr, "infra/image", access.ListVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return image.New().List(ctx, c.Writer)
		},
	}
}

func imageRemoveCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "remove",
		Usage:     tr.Get("Remove a container image"),
		ArgsUsage: "<name>",
		Before: beforeChecks(
			requireImageName(tr),
			requirePermission(tr, "infra/image/{0}", access.DeleteVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return image.New().Remove(ctx, c.Args().First(), c.Writer)
		},
	}
}

func imagePruneCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "prune",
		Usage: tr.Get("Removes dangling or unused images"),
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    "all",
				Aliases: []string{"a"},
				Usage:   tr.Get("Remove all images not used by a container"),
			},
		},
		Before: requirePermission(tr, "infra/image", access.DeleteVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return image.New().Prune(ctx, c.Bool("all"), c.Writer)
		},
	}
}
