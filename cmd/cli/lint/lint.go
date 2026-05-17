package lint

import (
	"log/slog"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/utils"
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

	if err := utils.BindFlags(v, cmd, StrictFlag, consts.DirFlag); err != nil {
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

		// --strict force-enables every policy linter regardless of the
		// linters: config. Without --strict, policies only run when the
		// user opts in via config (same semantics as layout rules).
		if v.GetBool(StrictFlag) {
			if lintSettings == nil {
				lintSettings = make(map[string]map[string]any)
			}
			for _, key := range postgresql.PolicyLinters {
				if _, ok := lintSettings[key]; !ok {
					lintSettings[key] = map[string]any{}
				}
			}
		}

		linter := lint.NewLinter(
			lint.WithDirectory(v.GetString(consts.DirFlag)),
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
