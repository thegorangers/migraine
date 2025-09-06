package migrate

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/app"
	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/storages"
	"github.com/thegorangers/migraine/internal/storages/goose"
	"github.com/thegorangers/migraine/pkg/lint"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "migrate"
	const gooseCommandName = "goose"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Migrate from",
	}

	gooseCmd := &cobra.Command{
		Use:   gooseCommandName,
		Short: "Migrate from goose",
		RunE:  runEGoose(v),
	}

	cmd.AddCommand(gooseCmd)

	cmd.Flags().StringP(datastruct.DirFlag, "d", "migrations", "Directory containing migrations")

	if err := v.BindPFlag(datastruct.DirFlag, cmd.Flags().Lookup(datastruct.DirFlag)); err != nil {
		return nil, err
	}

	return cmd, nil
}

func runEGoose(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		pool, err := pgxpool.New(cmd.Context(), v.GetString(datastruct.DSNFlag))
		if err != nil {
			return fmt.Errorf("couldn't connect to database: %w", err)
		}
		defer pool.Close()

		var lintSettings map[string]map[string]any
		if err := v.UnmarshalKey("linters", &lintSettings); err != nil {
			return err
		}

		linter := lint.NewLinter(
			lint.WithDirectory(v.GetString("dir")),
			lint.WithDriver("postgresql", postgresql.NewDriver(lintSettings, slog.Default())),
			lint.WithLogger(slog.Default()),
		)

		return app.NewApp(v, storages.NewRepo(pool), goose.NewRepo(pool)).MigrateFromGoose(cmd.Context(), v, linter)
	}
}
