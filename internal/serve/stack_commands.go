// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package serve

import (
	"context"
	"errors"
	"fmt"

	"github.com/urfave/cli/v3"

	"altlinux.space/alt-atomic/selenite/internal/access"
	"altlinux.space/alt-atomic/selenite/internal/compose"
	"altlinux.space/alt-atomic/selenite/internal/i18n"
)

func stackCommand(tr *i18n.Translator) *cli.Command {
	cmd := &cli.Command{
		Name:  "stack",
		Usage: tr.Get("Manage compose stacks"),
		Commands: []*cli.Command{
			stackDeployCommand(tr),
			stackListCommand(tr),
			stackUpCommand(tr),
			stackDownCommand(tr),
			stackRemoveCommand(tr),
			stackPsCommand(tr),
			stackLogsCommand(tr),
		},
	}
	return cmd
}

const stackNamePlaceholder = "<name>"

func errStackNameRequired(tr *i18n.Translator) error {
	return errors.New(tr.Get("stack name required"))
}

func requireStackName(tr *i18n.Translator) cli.BeforeFunc {
	return func(ctx context.Context, c *cli.Command) (context.Context, error) {
		if c.NArg() == 0 {
			return ctx, errStackNameRequired(tr)
		}
		return ctx, nil
	}
}

func stackDeployCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "deploy",
		Usage:     tr.Get("Create or update a stack from stdin (compose.yml)"),
		ArgsUsage: stackNamePlaceholder,
		Description: tr.Get("Writes the compose.yml read from stdin and brings the stack up. " +
			"If the stack already exists, it is updated in place."),
		Before: beforeChecks(
			requireStackName(tr),
			requirePermission(tr, "stack/{0}", access.CreateVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return compose.NewManager().Deploy(ctx, c.Args().First(), c.Reader, c.Writer)
		},
	}
}

func stackListCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:   "list",
		Usage:  tr.Get("List all stacks"),
		Before: requirePermission(tr, "stack", access.ListVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			names, err := compose.NewManager().List()
			if err != nil {
				return fmt.Errorf("%s: %w", tr.Get("failed to list stacks"), err)
			}
			if len(names) == 0 {
				_, _ = fmt.Fprintln(c.Writer, tr.Get("no stacks deployed"))
				return nil
			}
			for _, name := range names {
				_, _ = fmt.Fprintln(c.Writer, name)
			}
			return nil
		},
	}
}

func stackUpCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "up",
		Usage:     tr.Get("Start a stack"),
		ArgsUsage: stackNamePlaceholder,
		Before: beforeChecks(
			requireStackName(tr),
			requirePermission(tr, "stack/{0}", access.UpdateVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() == 0 {
				return errStackNameRequired(tr)
			}
			return compose.NewManager().Up(ctx, c.Args().First(), c.Writer)
		},
	}
}

func stackDownCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "down",
		Usage:     tr.Get("Stop a stack"),
		ArgsUsage: stackNamePlaceholder,
		Before: beforeChecks(
			requireStackName(tr),
			requirePermission(tr, "stack/{0}", access.UpdateVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() == 0 {
				return errStackNameRequired(tr)
			}
			return compose.NewManager().Down(ctx, c.Args().First(), c.Writer)
		},
	}
}

func stackRemoveCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "remove",
		Usage:     tr.Get("Remove a stack"),
		ArgsUsage: stackNamePlaceholder,
		Before: beforeChecks(
			requireStackName(tr),
			requirePermission(tr, "stack/{0}", access.DeleteVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return compose.NewManager().Remove(ctx, c.Args().First(), c.Writer)
		},
	}
}

func stackPsCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "ps",
		Usage:     tr.Get("Show stack container status"),
		ArgsUsage: stackNamePlaceholder,
		Before: beforeChecks(
			requireStackName(tr),
			requirePermission(tr, "stack/{0}", access.GetVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return compose.NewManager().Ps(ctx, c.Args().First(), c.Writer)
		},
	}
}

func stackLogsCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "logs",
		Usage:     tr.Get("Show stack logs"),
		ArgsUsage: fmt.Sprintf("%s [service]", stackNamePlaceholder),
		Before: beforeChecks(
			requireStackName(tr),
			requirePermission(tr, "stack/{0}", access.GetVerb),
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    "follow",
				Aliases: []string{"f"},
				Usage:   tr.Get("Follow log output"),
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			return compose.NewManager().Logs(ctx, c.Args().Get(0), c.Bool("follow"), c.Args().Get(1), c.Writer)
		},
	}
}
