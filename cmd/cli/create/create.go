package create

import (
	"log/slog"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/thegorangers/migraine/internal/datastruct"

	"github.com/thegorangers/migraine/internal/app"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "create"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Create a new migration",
		RunE:  runE(v),
	}

	cmd.Flags().StringP("name", "n", "", "Name of the migration, e.g. 'create_users_table'")
	cmd.Flags().StringP("dir", "d", "migrations", "Target directory where migration files will be created")
	cmd.Flags().String("change-set", "", "Change set identifier (e.g. version or feature name); used for group related migrations")

	return cmd, v.BindPFlags(cmd.Flags())
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		fm := app.NewFileManager(
			v.GetString("name"),
			app.WithDirectory(v.GetString("dir")),
			app.WithMode(datastruct.Mode(v.GetString("mode"))),
			app.WithChangeSet(v.GetString("change-set")),
			app.WithLogger(slog.Default()),
		)

		if err := fm.Create(); err != nil {
			return err
		}

		slog.Default().InfoContext(cmd.Context(), "Create complete successfully!")

		return nil
	}
}
