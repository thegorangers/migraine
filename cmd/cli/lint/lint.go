package lint

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/app"
)

const (
	StrictFlag = "strict"
	DirFlag    = "dir"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "lint"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:           commandName,
		Short:         "Check migrations",
		RunE:          runE(v),
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	cmd.Flags().Bool(StrictFlag, false, "Strict migration check")
	cmd.Flags().StringP(DirFlag, "d", "migrations", "Directory containing migrations")

	if err := v.BindPFlag(StrictFlag, cmd.Flags().Lookup(StrictFlag)); err != nil {
		return nil, err
	}
	if err := v.BindPFlag(DirFlag, cmd.Flags().Lookup(DirFlag)); err != nil {
		return nil, err
	}

	return cmd, nil
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		return app.NewApp(v, nil).Lint(cmd.Context(), v)
	}
}
