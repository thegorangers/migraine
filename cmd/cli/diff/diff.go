package diff

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/diff"
	"github.com/thegorangers/migraine/internal/utils"
	"github.com/thegorangers/migraine/internal/utils/prompt"
)

const (
	changelogFileFlag = "changelog"
)

// NewCommand creates the diff command.
func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   "diff",
		Short: "Show differences in migration states",
		Long: `Diff shows the current state of migrations across three sources:
  - Local migration files
  - changelog.yml
  - Database (if DSN is configured)

Use this command to check what needs to be synchronized before running 'apply'.
This command is similar to 'kubectl diff' in Kubernetes.`,
		RunE: runE(v),
	}

	cmd.Flags().StringP(consts.DirFlag, "d", consts.DefaultMigrationDir, "Directory containing migrations")
	cmd.Flags().String(changelogFileFlag, "changelog.yml", "Changelog file name")

	if err := utils.BindFlags(v, cmd, consts.DirFlag, changelogFileFlag); err != nil {
		return nil, err
	}

	return cmd, nil
}

func runE(v *viper.Viper) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		logger := slog.Default()

		migrationDir := v.GetString(consts.DirFlag)
		changelogFile := v.GetString(changelogFileFlag)

		dsnAnswer := prompt.New(
			prompt.WithMessage[string]("What is the DSN for connecting to the database?"),
			prompt.WithDefaultValue(v.GetString(consts.DSNFlag)),
			prompt.WithChallenge(utils.SanitizeString),
		)

		pool, err := pgxpool.New(ctx, dsnAnswer.Prompt(ctx))
		if err != nil {
			return fmt.Errorf("failed to connect to database: %w", err)
		}
		defer pool.Close()

		uc := diff.New(migraine.NewRepo(pool),
			diff.WithMigrationDir(migrationDir),
			diff.WithChangelogFile(changelogFile),
			diff.WithLogger(logger),
		)

		return uc.Execute(ctx)
	}
}
