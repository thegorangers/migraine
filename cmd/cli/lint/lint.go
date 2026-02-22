package lint

import (
	"log/slog"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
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
	cmd.Flags().StringP(consts.DirFlag, "d", "migrations", "Directory containing migrations")

	if err := v.BindPFlag(StrictFlag, cmd.Flags().Lookup(StrictFlag)); err != nil {
		return nil, err
	}

	if err := v.BindPFlag(consts.DirFlag, cmd.Flags().Lookup(consts.DirFlag)); err != nil {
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

		if err := linter.Lint(cmd.Context()); err != nil {
			return err
		}

		slog.Default().InfoContext(cmd.Context(), "Lint complete successfully!")

		return nil
	}
}
