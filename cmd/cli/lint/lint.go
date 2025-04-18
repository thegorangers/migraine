package lint

import (
	"log/slog"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	pkg "github.com/thegorangers/migraine/pkg/lint"
  "github.com/thegorangers/migraine/pkg/lint/drivers/postgresql"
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

	cmd.Flags().Bool("strict", false, "Strict migration check")
	cmd.Flags().StringP("dir", "d", "migrations", "Directory containing migrations")

	return cmd, nil
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		var lintSettings map[string]map[string]any
		if err := v.UnmarshalKey("linters", &lintSettings); err != nil {
			return err
		}

		linter := pkg.NewLinter(
			pkg.WithDirectory(v.GetString("dir")),
			pkg.WithDriver("postgresql", postgresql.NewDriver(lintSettings, slog.Default())),
			pkg.WithLogger(slog.Default()),
		)

		if _err := linter.Lint(cmd.Context()); _err != nil {
			return _err
		}

		slog.Default().InfoContext(cmd.Context(), "Lint complete successfully!")

		return nil
	}
}
