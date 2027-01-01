// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package app

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/urfave/cli/v3"

	"altlinux.space/alt-atomic/selenite/internal/diskguard"
	"altlinux.space/alt-atomic/selenite/internal/machine"
	"altlinux.space/alt-atomic/selenite/internal/privdrop"
	"altlinux.space/alt-atomic/selenite/internal/serve"
)

func Run(ctx context.Context) error {
	rootCmd := &cli.Command{
		Name: "selenite-controller",
		Commands: []*cli.Command{
			{
				Name: "serve",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "host",
						Value: "0.0.0.0",
					},
					&cli.IntFlag{
						Name:  "port",
						Value: 23234,
					},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					return serve.Serve(ctx, serve.ServeOptions{
						Host: c.String("host"),
						Port: c.Int("port"),
					})
				},
			},
			{
				Name:   "_diskguard-gate",
				Hidden: true,
				Action: func(context.Context, *cli.Command) error {
					return checkAutostart(diskguard.Default())
				},
			},
			{
				Name:   "_dashboard-set-network",
				Hidden: true,
				Action: func(ctx context.Context, c *cli.Command) error {
					if os.Geteuid() != 0 {
						return errors.New("must be run as root")
					}

					if _, err := privdrop.ToUser(privdrop.SeleniteControllerUser); err != nil {
						return fmt.Errorf("privdrop: %w", err)
					}

					return machine.New().DashboardSetNetwork(ctx, c.Reader, c.Writer)
				},
			},
			{
				Name:   "_dashboard-get-network",
				Hidden: true,
				Action: func(ctx context.Context, c *cli.Command) error {
					if os.Geteuid() != 0 {
						return errors.New("must be run as root")
					}

					if _, err := privdrop.ToUser(privdrop.SeleniteControllerUser); err != nil {
						return fmt.Errorf("privdrop: %w", err)
					}

					return machine.New().DashboardGetNetwork(ctx, c.Reader, c.Writer)
				},
			},
		},
	}
	if err := rootCmd.Run(ctx, os.Args); err != nil {
		return fmt.Errorf("failed to run root command: %w", err)
	}
	return nil
}

// For systemd ExecCondition, exit 1 skips the unit and 255 triggers its
// on-failure retry. DiskGuard owns selective restarts after an emergency.
func checkAutostart(g *diskguard.Guard) cli.ExitCoder {
	if err := g.Check(diskguard.OpWorkloadStart); err != nil {
		return cli.Exit(err, 1)
	}
	s, err := g.Sample()
	if err != nil {
		return cli.Exit(err, 255)
	}
	if level := diskguard.LevelFor(s); level != diskguard.PhaseNormal {
		return cli.Exit(fmt.Sprintf("disk pressure %s: container autostart is blocked", level), 255)
	}
	return nil
}
