package create

import (
	"fmt"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/thegorangers/migraine/internal/app"
	"log/slog"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "create"

	// TODO @e4t4g - see: https://github.com/thegorangers/migraine/issues/6
	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Create a new migration",
		RunE:  runE(v),
	}

	cmd.Flags().StringP("name", "n", "", "Name of the migration, e.g. 'create_users_table'")
	cmd.Flags().StringP("dir", "d", "migrations", "Target directory where migration files will be created")
	cmd.Flags().String("change-set", "", "Change set identifier (e.g. version or feature name); used to group related migrations")
	cmd.Flags().StringP("mode", "m", "change-set", "Migration mode. change-set|plain")

	return cmd, v.BindPFlags(cmd.Flags())
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		var c app.Creator

		name := v.GetString("name")
		dir := v.GetString("dir")
		mode := v.GetString("mode")
		cs := v.GetString("change-set")

		switch mode {
		case "plain":
			c = app.Creator{Mode: mode, Dir: dir, Name: name}
		case "change-set":
			c = app.Creator{Mode: mode, Dir: dir, ChangeSet: cs, Name: name}
		default:
			return fmt.Errorf("unknown mode: %s", mode)
		}

		err := c.Create()
		if err != nil {
			return err
		}

		slog.Default().InfoContext(cmd.Context(), "Lint complete successfully!")
		return nil
	}

}
