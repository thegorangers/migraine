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

type ExecuteCommand func(*viper.Viper) (*cobra.Command, error)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	v := viper.New()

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

	rootCmd, err := root.NewCommand(v)
	if err != nil {
		return fmt.Errorf("failed to create command: %w", err)
	}

	for i := range list {
		cmd, err := list[i](v)
		if err != nil {
			return fmt.Errorf("failed to create command: %w", err)
		}

		rootCmd.AddCommand(cmd)
	}

	if _err := rootCmd.ExecuteContext(ctx); _err != nil {
		return fmt.Errorf("failed to execute: %w\nSee '%s -h' for help", _err, rootCmd.CommandPath())
	}

	return nil
}
