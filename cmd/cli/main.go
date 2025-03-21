package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/cmd/cli/create"
	"github.com/thegorangers/migraine/cmd/cli/initcmd"
	"github.com/thegorangers/migraine/cmd/cli/lint"
	"github.com/thegorangers/migraine/cmd/cli/root"
	"github.com/thegorangers/migraine/cmd/cli/version"
	"github.com/thegorangers/migraine/internal/app"
)

type ExecuteCommand func(*app.App) (*cobra.Command, error)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	v := viper.New()
	v.SetConfigType("yaml")

	migraine := app.NewApp(v)
	defer migraine.TerminateApp(ctx)

	if err := execute(ctx, migraine); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "%s\n", err)
	}
}

func execute(ctx context.Context, migraine *app.App) error {
	list := []ExecuteCommand{
		version.NewCommand,
		initcmd.NewCommand,
		create.NewCommand,
		lint.NewCommand,
	}

	rootCmd, err := root.NewCommand(ctx, migraine.GetViper())
	if err != nil {
		return fmt.Errorf("failed to create command: %w", err)
	}

	for i := range list {
		cmd, err := list[i](migraine)
		if err != nil {
			return fmt.Errorf("failed to create command: %w", err)
		}

		rootCmd.AddCommand(cmd)
	}

	if err := rootCmd.ExecuteContext(ctx); err != nil {
		return fmt.Errorf("failed to execute: %w\nSee '%s -h' for help", err, rootCmd.CommandPath())
	}

	return nil
}
