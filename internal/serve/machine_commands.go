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
	"altlinux.space/alt-atomic/selenite/internal/i18n"
	"altlinux.space/alt-atomic/selenite/internal/machine"
)

const (
	imagePlaceholder   = "<image>"
	servicePlaceholder = "<service>"
)

func errImageRequired(tr *i18n.Translator) error {
	return errors.New(tr.Get("image required"))
}

func machineCommands(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "machine",
		Usage: tr.Get("Manage machine lifecycle and configuration"),
		Commands: []*cli.Command{
			logsCommand(tr),
			dmesgCommand(tr),
			infoCommand(tr),
			recoverCommand(tr),
			rebootCommand(tr),
			upgradeCommand(tr),
			rollbackCommand(tr),
			switchCommand(tr),
			configCommand(tr),
		},
	}
}

func recoverCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "recover",
		Usage: tr.Get("Restore normal operation after an emergency"),
		Description: tr.Get("Run this command after resolving the cause of the emergency. " +
			"If recovery checks pass, the machine resumes normal operation and starts " +
			"the containers it stopped during the emergency."),
		Before: requirePermission(tr, "machine/recover", access.InvokeVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return machine.New().Recover(ctx, c.Writer)
		},
	}
}

func dmesgCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:   "dmesg",
		Usage:  tr.Get("Show kernel ring buffer messages"),
		Before: requirePermission(tr, "machine/dmesg", access.GetVerb),
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    "ctime",
				Aliases: []string{"T"},
				Usage:   tr.Get("Print human readable timestamps"),
			},
			&cli.StringFlag{
				Name:    "level",
				Aliases: []string{"l"},
				Usage:   tr.Get("Restrict output to given levels (e.g. err,warn)"),
			},
			&cli.BoolFlag{
				Name:    "follow",
				Aliases: []string{"w"},
				Usage:   tr.Get("Wait for new messages"),
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			return machine.New().Dmesg(ctx, c.Writer, c.Bool("ctime"), c.String("level"), c.Bool("follow"))
		},
	}
}

func logsCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "logs",
		Usage:     tr.Get("Show system logs"),
		ArgsUsage: fmt.Sprintf("[%s]", servicePlaceholder),
		Before:    requirePermission(tr, "machine/logs", access.GetVerb),
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:    "lines",
				Aliases: []string{"n"},
				Value:   100,
				Usage:   tr.Get("Number of lines to show (-1 for all)"),
			},
			&cli.BoolFlag{
				Name:    "follow",
				Aliases: []string{"f"},
				Usage:   tr.Get("Follow log output"),
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			return machine.New().Logs(ctx, c.Writer, c.Int("lines"), c.Bool("follow"), c.Args().First())
		},
	}
}

func infoCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:   "info",
		Usage:  tr.Get("Show machine info"),
		Before: requirePermission(tr, "machine/info", access.GetVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return machine.New().Info(ctx, c.Writer)
		},
	}
}

func rebootCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:   "reboot",
		Usage:  tr.Get("Reboot the machine"),
		Before: requirePermission(tr, "machine/reboot", access.InvokeVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return machine.New().Reboot(ctx, c.Writer)
		},
	}
}

func upgradeCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "upgrade",
		Usage: tr.Get("Upgrade to the latest system image"),
		Description: tr.Get("Pulls the newest OS image with bootc and stages it for the next boot. " +
			"Run 'machine reboot' to apply it."),
		Before: requirePermission(tr, "machine/upgrade", access.InvokeVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return machine.New().Upgrade(ctx, c.Writer)
		},
	}
}

func rollbackCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "rollback",
		Usage: tr.Get("Roll back to the previous system image"),
		Description: tr.Get("Switches back to the previously staged OS image. " +
			"Run 'machine reboot' to apply it."),
		Before: requirePermission(tr, "machine/rollback", access.InvokeVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return machine.New().Rollback(ctx, c.Writer)
		},
	}
}

func switchCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "switch",
		Usage:     tr.Get("Switch to a different system image"),
		ArgsUsage: imagePlaceholder,
		Description: tr.Get("Stages the given OS image for the next boot. " +
			"Run 'machine reboot' to apply it."),
		Before: requirePermission(tr, "machine/switch", access.InvokeVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.NArg() == 0 {
				return errImageRequired(tr)
			}
			return machine.New().Switch(ctx, c.Writer, c.Args().First())
		},
	}
}

func configCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "config",
		Usage: tr.Get("Manage machine config"),
		Commands: []*cli.Command{
			applyConfigCommand(tr),
			patchConfigCommand(tr),
			showConfigCommand(tr),
		},
	}
}

func applyConfigCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:   "apply",
		Usage:  tr.Get("Apply machine config from stdin"),
		Before: requirePermission(tr, "machine/config", access.UpdateVerb),
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  "reboot",
				Usage: tr.Get("Reboot after the config is applied"),
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			m := machine.New()
			if err := m.ApplyConfig(ctx, c.Reader, c.Writer); err != nil {
				return fmt.Errorf("applyConfig: %w", err)
			}

			if c.Bool("reboot") {
				if err := m.Reboot(ctx, c.Writer); err != nil {
					return fmt.Errorf("reboot: %w", err)
				}
			}
			return nil
		},
	}
}

func patchConfigCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:  "patch",
		Usage: tr.Get("Patch machine config from stdin"),
		Description: tr.Get("Applies patches read from stdin to the machine config. " +
			"Each YAML document must be an RFC 7396 merge patch or an RFC 6902 JSON Patch." +
			" Documents are separated by '---' and applied in order."),
		Before: requirePermission(tr, "machine/config", access.UpdateVerb),
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  "reboot",
				Usage: tr.Get("Reboot after the patch is applied"),
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			m := machine.New()
			if err := m.ApplyPatch(ctx, c.Reader, c.Writer); err != nil {
				return fmt.Errorf("applyConfig: %w", err)
			}

			if c.Bool("reboot") {
				if err := m.Reboot(ctx, c.Writer); err != nil {
					return fmt.Errorf("reboot: %w", err)
				}
			}
			return nil
		},
	}
}

func showConfigCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:   "show",
		Usage:  tr.Get("Show the current machine config"),
		Before: requirePermission(tr, "machine/config", access.GetVerb),
		Action: func(ctx context.Context, c *cli.Command) error {
			return machine.New().ShowConfig(ctx, c.Writer)
		},
	}
}
