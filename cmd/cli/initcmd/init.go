package initcmd

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/app"
	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "init"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:      commandName,
		Short:    "Init the migraine",
		PreRunE:  postRunE(v), // TODO delete
		RunE:     runE(v),
		PostRunE: postRunE(v),
	}

	return cmd, nil
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		if v.GetString(datastruct.DSNFlag) == "" {
			return nil
		}

		pool, err := pgxpool.New(cmd.Context(), v.GetString(datastruct.DSNFlag))
		if err != nil {
			return fmt.Errorf("couldn't connect to changelog_to_db: %w", err)
		}
		defer pool.Close()

		return app.NewApp(v, migraine.NewRepo(pool), nil).CreateInitTable(cmd.Context())
	}
}

func postRunE(v *viper.Viper) ExecuteCommand {
	return func(_ *cobra.Command, _ []string) error {
		if err := v.ReadInConfig(); errors.Is(err, fs.ErrNotExist) {
			// TODO сейчас в конфиг попадают лишние параметры
			return v.WriteConfig()
		}

		return nil
	}
}
