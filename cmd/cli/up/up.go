package up

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/app"
	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/pkg/lint"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "up"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:        commandName,
		Short:      "Migrate UP",
		Deprecated: "use 'apply' instead",
		RunE:       runE(v),
	}

	cmd.Flags().StringP(datastruct.DirFlag, "d", "migrations", "Directory containing migrations")
	cmd.Flags().String(datastruct.ChangeSetFlag, "", "change-set to stop after")
	cmd.Flags().Bool(datastruct.StrictFlag, false, "strict mode")

	if err := v.BindPFlag(datastruct.DirFlag, cmd.Flags().Lookup(datastruct.DirFlag)); err != nil {
		return nil, err
	}
	if err := v.BindPFlag(datastruct.ChangeSetFlag, cmd.Flags().Lookup(datastruct.ChangeSetFlag)); err != nil {
		return nil, err
	}
	if err := v.BindPFlag(datastruct.StrictFlag, cmd.Flags().Lookup(datastruct.StrictFlag)); err != nil {
		return nil, err
	}

	return cmd, nil
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		if v.GetBool("v2") {
			// TODO: implement v2 migrations using usecases.RunMigrations
			return nil
		}
		pool, err := pgxpool.New(cmd.Context(), v.GetString(datastruct.DSNFlag))
		if err != nil {
			return fmt.Errorf("couldn't connect to changelog_to_db: %w", err)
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

		return app.NewApp(v, migraine.NewRepo(pool), nil).MigrateUp(cmd.Context(), v, linter)
	}
}
