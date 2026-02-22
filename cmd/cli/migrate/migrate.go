package migrate

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	gooseCmd "github.com/thegorangers/migraine/cmd/cli/migrate/goose"
	"github.com/thegorangers/migraine/internal/consts"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "migrate"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Migrate from",
	}

	command, err := gooseCmd.NewCommand(v)
	if err != nil {
		return nil, err
	}

	cmd.AddCommand(command)

	cmd.Flags().StringP(consts.DirFlag, "d", "migrations", "Directory containing migrations")

	if err := v.BindPFlag(consts.DirFlag, cmd.Flags().Lookup(consts.DirFlag)); err != nil {
		return nil, err
	}

	return cmd, nil
}
