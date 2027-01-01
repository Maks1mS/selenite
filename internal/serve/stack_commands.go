// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package serve

import (
	"context"
	"errors"
	"fmt"

	"charm.land/ssh"
	"github.com/urfave/cli/v3"

	"altlinux.space/alt-atomic/selenite/internal/access"
	"altlinux.space/alt-atomic/selenite/internal/compose"
	"altlinux.space/alt-atomic/selenite/internal/i18n"
	"altlinux.space/alt-atomic/selenite/internal/sshpty"
)

func stackCommand(sess ssh.Session, tr *i18n.Translator) *cli.Command {
	cmd := &cli.Command{
		Name:  "stack",
		Usage: tr.Get("Manage compose stacks"),
		Commands: []*cli.Command{
			stackDeployCommand(tr),
			stackListCommand(tr),
			stackShowCommand(tr),
			stackUpCommand(tr),
			stackDownCommand(tr),
			stackRemoveCommand(tr),
			stackPsCommand(tr),
			stackLogsCommand(tr),
			stackExecCommand(sess, tr),
			stackCpCommand(sess, tr),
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

func requireExecArgs(tr *i18n.Translator) cli.BeforeFunc {
	return func(ctx context.Context, c *cli.Command) (context.Context, error) {
		switch {
		case c.NArg() < 2:
			return ctx, errors.New(tr.Get("service name required"))
		case c.NArg() < 3:
			return ctx, errors.New(tr.Get("command is required"))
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

func stackShowCommand(tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "show",
		Usage:     tr.Get("Show stack configuration (compose.yml)"),
		ArgsUsage: stackNamePlaceholder,
		Before: beforeChecks(
			requireStackName(tr),
			requirePermission(tr, "stack/{0}", access.ReadVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return compose.NewManager().Show(c.Args().First(), c.Writer)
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

const stackExecArgsUsage = "<service> <command> [args...]"

func stackExecCommand(sess ssh.Session, tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "exec",
		Usage:     tr.Get("Run a command in a service container"),
		ArgsUsage: fmt.Sprintf("%s %s", stackNamePlaceholder, stackExecArgsUsage),
		Description: tr.Get("Runs a command in a running service container.\n" +
			"Use `ssh -t` for an interactive session.\n" +
			"Requires the `invoke` permission on `stack/<name>`."),
		Metadata: map[string]any{
			"examples": []string{
				"ssh -t server stack exec myapp web sh",
				"ssh -t server stack exec -u postgres myapp db psql",
				"ssh server stack exec -w /app myapp web npm test",
				"echo data | ssh server stack exec myapp web cat",
			},
		},
		StopOnNthArg: new(1),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "user", Aliases: []string{"u"}, Usage: tr.Get("Container user (name or UID[:GID], 0 for root)")},
			&cli.StringFlag{Name: "workdir", Aliases: []string{"w"}, Usage: tr.Get("Working directory inside the container")},
		},
		Before: beforeChecks(
			requireStackName(tr),
			requireExecArgs(tr),
			requirePermission(tr, "stack/{0}", access.InvokeVerb),
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			args := c.Args().Slice()
			name, service, command := args[0], args[1], args[2:]

			tty := sshpty.Attach(sess)
			if tty != nil {
				defer tty.Close()
			}
			ctx, cancel := sshpty.NotifyContext(ctx, sess)
			defer cancel()

			opts := compose.ExecOptions{
				Stdin:  c.Reader,
				Stdout: c.Writer,
				Stderr: c.ErrWriter,
			}
			if tty != nil {
				opts = compose.ExecOptions{
					Stdin:    tty.File,
					Stdout:   tty.File,
					Stderr:   tty.File,
					Terminal: true,
					Term:     tty.Term,
				}
			}
			opts.User = c.String("user")
			opts.Workdir = c.String("workdir")
			return compose.NewManager().Exec(ctx, name, service, command, opts)
		},
	}
}

func stackCpCommand(sess ssh.Session, tr *i18n.Translator) *cli.Command {
	return &cli.Command{
		Name:      "cp",
		Usage:     tr.Get("Copy files and directories to or from a service container"),
		ArgsUsage: "<name> <source> <destination>",
		Description: tr.Get("Use `-` for a tar stream and `service:path` for the container path.\n" +
			"Upload to an existing directory. Use SSH without a terminal.\n" +
			"Requires the `invoke` permission on `stack/<name>`."),
		Metadata: map[string]any{
			"examples": []string{
				"tar -cf - config.yml | ssh server stack cp myapp - web:/tmp",
				"ssh server stack cp myapp web:/tmp/config.yml - | tar -xOf - > config.yml",
				"tar -cf - data | ssh server stack cp myapp - web:/tmp",
				"ssh server stack cp myapp web:/tmp/data - > data.tar",
			},
		},
		StopOnNthArg: new(1),
		Before:       beforeChecks(requireStackName(tr), requirePermission(tr, "stack/{0}", access.InvokeVerb)),
		Action: func(ctx context.Context, c *cli.Command) error {
			if sess != nil {
				if _, _, ok := sess.Pty(); ok {
					return errors.New(tr.Get("file transfer requires SSH without a terminal"))
				}
			}
			args := c.Args().Tail()
			if err := compose.ValidateCopyArgs(args); err != nil {
				if errors.Is(err, compose.ErrCopyArgs) {
					return errors.New(tr.Get("expected - service:path or service:path -"))
				}
				return fmt.Errorf("cp: %w", err)
			}
			ctx, cancel := sshpty.NotifyContext(ctx, sess)
			defer cancel()
			return compose.NewManager().Copy(ctx, c.Args().First(), args, c.Reader, c.Writer, c.ErrWriter)
		},
	}
}
