package lint

import (
	"log/slog"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/app"
	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/pkg/lint"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql"
)

const (
	StrictFlag = "strict"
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
	cmd.Flags().StringP(datastruct.DirFlag, "d", "migrations", "Directory containing migrations")

	if err := v.BindPFlag(StrictFlag, cmd.Flags().Lookup(StrictFlag)); err != nil {
		return nil, err
	}

	if err := v.BindPFlag(datastruct.DirFlag, cmd.Flags().Lookup(datastruct.DirFlag)); err != nil {
		return nil, err
	}

	return cmd, nil
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		var lintSettings map[string]map[string]any
		if err := v.UnmarshalKey("linters", &lintSettings); err != nil {
			return err
		}

		linter := lint.NewLinter(
			lint.WithDirectory(v.GetString("dir")),
			lint.WithDriver("postgresql", postgresql.NewDriver(lintSettings, slog.Default())),
			lint.WithLogger(slog.Default()),
		)

		return app.NewApp(v, nil, nil).Lint(cmd.Context(), v, linter)
	}
}
