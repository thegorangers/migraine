package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/cmd/cli/apply"
	"github.com/thegorangers/migraine/cmd/cli/create"
	"github.com/thegorangers/migraine/cmd/cli/diff"
	"github.com/thegorangers/migraine/cmd/cli/down"
	"github.com/thegorangers/migraine/cmd/cli/initcmd"
	"github.com/thegorangers/migraine/cmd/cli/lint"
	"github.com/thegorangers/migraine/cmd/cli/migrate"
	"github.com/thegorangers/migraine/cmd/cli/rollout"
	"github.com/thegorangers/migraine/cmd/cli/root"
	"github.com/thegorangers/migraine/cmd/cli/up"
	"github.com/thegorangers/migraine/cmd/cli/version"
	"github.com/thegorangers/migraine/internal/datastruct"
)

type ExecuteCommand func(*viper.Viper) (*cobra.Command, error)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	v := viper.New()

	if err := execute(ctx, v); err != nil {
		code := datastruct.CodeGeneralError

		switch {
		case errors.Is(err, context.Canceled):
			code = datastruct.CodeScriptTerminated
		case strings.Contains(err.Error(), "unknown command"):
			code = datastruct.CodeCommandNotFound
		}

		slog.Default().ErrorContext(ctx, "Application failure", slog.Any("error", err), slog.Int("code", code))
		os.Exit(code)
	}
}

func execute(ctx context.Context, v *viper.Viper) error {
	list := []ExecuteCommand{
		version.NewCommand,
		initcmd.NewCommand,
		create.NewCommand,
		lint.NewCommand,
		up.NewCommand,
		down.NewCommand,
		migrate.NewCommand,
		apply.NewCommand,
		rollout.NewCommand,
		diff.NewCommand,
	}

	rootCmd, err := root.NewCommand(v)
	if err != nil {
		return fmt.Errorf("failed to create root command: %w", err)
	}

	for i := range list {
		cmd, _err := list[i](v)
		if _err != nil {
			return fmt.Errorf("failed to create %d command: %w", i+1, _err)
		}

		rootCmd.AddCommand(cmd)
	}

	if _err := rootCmd.ExecuteContext(ctx); _err != nil {
		return fmt.Errorf("command failed: %w", _err)
	}

	return nil
}
