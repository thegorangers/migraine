package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/cmd/cli/create"
	"github.com/thegorangers/migraine/cmd/cli/initcmd"
	"github.com/thegorangers/migraine/cmd/cli/lint"
	"github.com/thegorangers/migraine/cmd/cli/root"
	"github.com/thegorangers/migraine/cmd/cli/version"
	"github.com/thegorangers/migraine/internal/app"
	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/storages"
)

type ExecuteCommand func(*app.App) (*cobra.Command, error)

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

	rootCmd, err := root.NewCommand(ctx, v)
	if err != nil {
		return fmt.Errorf("failed to create command: %w", err)
	}

	pool, err := pgxpool.New(ctx, v.GetString(datastruct.DSNFlag))
	if err != nil {
		log.Fatal("couldn't connect to database:", err)
	}
	defer pool.Close()

	migraine := app.NewApp(v, storages.NewRepo(pool))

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
