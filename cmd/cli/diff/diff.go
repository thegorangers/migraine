package diff

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/diff"
	"github.com/thegorangers/migraine/internal/utils/prompt"
)

const (
	changelogFileFlag = "changelog"
	verboseFlag       = "verbose"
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

	cmd.Flags().StringP(datastruct.DirFlag, "d", datastruct.DefaultMigrationDir, "Directory containing migrations")
	cmd.Flags().String(changelogFileFlag, "changelog.yml", "Changelog file name")
	cmd.Flags().BoolP(verboseFlag, "v", false, "Show detailed information about each difference")

	err := v.BindPFlag(datastruct.DirFlag, cmd.Flags().Lookup(datastruct.DirFlag))
	if err != nil {
		return nil, err
	}

	err = v.BindPFlag(changelogFileFlag, cmd.Flags().Lookup(changelogFileFlag))
	if err != nil {
		return nil, err
	}

	return cmd, nil
}

func runE(v *viper.Viper) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		logger := slog.Default()

		migrationDir := v.GetString(datastruct.DirFlag)
		changelogFile := v.GetString(changelogFileFlag)

		dsnAnswer := prompt.New(
			prompt.WithMessage[string]("What is the DSN for connecting to the database?"),
			prompt.WithDefaultValue(v.GetString(datastruct.DSNFlag)),
			prompt.WithChallenge(sanitizeString),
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

func sanitizeString(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(strings.ToLower(s)), " ", "_")
}
