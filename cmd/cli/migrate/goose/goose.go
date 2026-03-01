package goose

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	gooserepo "github.com/thegorangers/migraine/internal/repositories/goose"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "goose"

	//nolint:exhaustruct
	return &cobra.Command{
		Use:   commandName,
		Short: "Migrate from goose",
		RunE:  runE(v),
	}, nil
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		pool, err := pgxpool.New(cmd.Context(), v.GetString(consts.DSNFlag))
		if err != nil {
			return fmt.Errorf("couldn't connect to changelog_to_db: %w", err)
		}
		defer pool.Close()

		return migrateFromGoose(cmd.Context(), v, migraine.NewRepo(pool), gooserepo.NewRepo(pool))
	}
}
