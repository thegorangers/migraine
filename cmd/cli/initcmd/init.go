package initcmd

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/config"
	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "init"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:      commandName,
		Short:    "Init the migraine",
		RunE:     runE(v),
		PostRunE: postRunE(v),
	}

	return cmd, nil
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		if v.GetString(consts.DSNFlag) == "" {
			return nil
		}

		pool, err := pgxpool.New(cmd.Context(), v.GetString(consts.DSNFlag))
		if err != nil {
			return fmt.Errorf("couldn't connect to changelog_to_db: %w", err)
		}
		defer pool.Close()

		return migraine.NewRepo(pool).CreateMigraineRevisionsTable(cmd.Context())
	}
}

func postRunE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		var notFoundErr viper.ConfigFileNotFoundError

		err := v.ReadInConfig()
		if errors.Is(err, fs.ErrNotExist) || errors.As(err, &notFoundErr) {
			// Use Builder pattern to create and write config
			configFile := v.ConfigFileUsed()
			if configFile == "" {
				configFile = consts.MigraineConfigFileName
			}

			return config.NewBuilder(
				config.WithViper(v),
				config.WithFileName(configFile),
				config.WithLogger(slog.Default()),
				config.WithOutputWriter(cmd.OutOrStdout()),
			).Build(cmd.Context())
		}

		return nil
	}
}
