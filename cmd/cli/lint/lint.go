package lint

import (
	"github.com/spf13/cobra"

	"github.com/thegorangers/migraine/internal/app"
	pkg "github.com/thegorangers/migraine/pkg/lint"
)

func NewCommand(migraine *app.App) (*cobra.Command, error) {
	const commandName = "lint"

	// TODO @apologiz - see: https://github.com/thegorangers/migraine/issues/7
	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Check migrations",
		RunE: func(cmd *cobra.Command, _ []string) error {
			// TODO implement me

			linter, err := pkg.NewLinter(pkg.WithDirectory(migraine.GetViper().GetString("dir")))
			if err != nil {
				return err
			}

			cmd.Context() // TODO use it

			return linter.Lint()
		},
	}

	cmd.Flags().BoolP("strict", "s", false, "Strict migration check")
	cmd.Flags().StringP("dir", "d", "migrations", "Directory containing migrations")

	return cmd, migraine.GetViper().BindPFlags(cmd.Flags())
}
