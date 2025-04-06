package lint

import (
	"log/slog"
	"os"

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
		//nolint:exhaustruct
		logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			AddSource: v.GetBool("logger.add_source"),
			Level:     slog.Level(v.GetInt("logger.level")), // TODO уровень логирования из конфига
		}))

		linter := pkg.NewLinter(
			pkg.WithDirectory(v.GetString("dir")),
			pkg.WithDriver("postgresql", postgresql.NewDriver(v.GetStringMap("linters"), logger)),
			pkg.WithLogger(logger),
		)

		if _err := linter.Lint(cmd.Context()); _err != nil {
			return _err
		}

		logger.InfoContext(cmd.Context(), "Lint complete successfully!")

		return nil
	}
}
