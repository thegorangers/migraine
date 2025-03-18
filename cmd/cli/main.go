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
)

type ExecuteCommand func(context.Context, *viper.Viper) (*cobra.Command, error)

func main() {
	// migraine := app.InitApp()
	// root.Execute(migraine)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	v := viper.New()
	v.SetConfigType("yaml")

	if err := execute(ctx, v); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "%s\n", err)
	}
}

func execute(ctx context.Context, v *viper.Viper) error {
	list := []ExecuteCommand{
		version.NewCommand,
		initcmd.NewCommand,
		create.NewCommand,
		lint.NewCommand,
	}

	rootCmd, err := root.NewCommand(ctx, v)
	if err != nil {
		return fmt.Errorf("failed to create command: %w", err)
	}

	for i := range list {
		cmd, err := list[i](ctx, v)
		if err != nil {
			return fmt.Errorf("failed to create command: %w", err)
		}

		rootCmd.AddCommand(cmd)
	}

	if err := rootCmd.Execute(); err != nil {
		return fmt.Errorf("failed to execute: %w\nSee '%s -h' for help", err, rootCmd.CommandPath())
	}

	return nil
}
