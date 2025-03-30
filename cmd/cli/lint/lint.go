package lint

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	pkg "github.com/thegorangers/migraine/pkg/lint"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "lint"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Check migrations",
		RunE:  runE(v),
	}

	cmd.Flags().Bool("strict", false, "Strict migration check")
	cmd.Flags().StringP("dir", "d", "migrations", "Directory containing migrations")

	return cmd, nil
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		linter, err := pkg.NewLinter(pkg.WithDirectory(v.GetString("dir")))
		if err != nil {
			return err
		}

		return linter.Lint(cmd.Context())
	}
}
