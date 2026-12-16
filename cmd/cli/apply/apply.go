package apply

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/downsource"
	"github.com/thegorangers/migraine/internal/reconciler/poviders/changelogtodb"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	applyuc "github.com/thegorangers/migraine/internal/usecases/apply"
	"github.com/thegorangers/migraine/internal/utils"
	"github.com/thegorangers/migraine/internal/utils/prompt"
)

const (
	changelogFileFlag      = "changelog"
	tagFlag                = "tag"
	yesFlag                = "yes"
	historyDirFlag         = "history-dir"
	allowMixedRollbackFlag = "allow-mixed-rollback-sources"
)

// NewCommand creates the apply command.
func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Bring the database in line with changelog.yml",
		Long: `Apply reconciles two states:
  1. changelog.yml together with the migration files it records
  2. the database, as recorded in migraine_revisions

It will:
  - check that the migration directory agrees with its changelog, and refuse
    to apply a file whose recorded hash is missing or no longer matches it
  - show the plan and apply the pending migrations after confirmation
  - with --tag, roll back to that tag when the database is ahead of it

Apply never writes changelog.yml. Filling in hashes is 'migraine fmt', which
runs in a repository; here the directory is only read. Without --dsn there is
nothing to apply, so the directory is checked and the findings reported.`,
		RunE: runE(v),
	}

	cmd.Flags().StringP(consts.DirFlag, "d", consts.DefaultMigrationDir, "Directory containing migrations")
	cmd.Flags().String(changelogFileFlag, consts.ChangeLogFileName, "Changelog file name")
	cmd.Flags().String(tagFlag, "", "Deploy tag for this migration run (e.g., v1.1.2)")
	cmd.Flags().BoolP(yesFlag, "y", false, "Automatic yes to prompts; assume \"yes\" as answer")
	cmd.Flags().String(historyDirFlag, downsource.DefaultHistoryDir,
		"Archived catalogue of the applied version, used for down migrations when rolling back")
	cmd.Flags().Bool(allowMixedRollbackFlag, false,
		"Allow a rollback to draw some down migrations from the archive and the rest from the copies recorded at apply time")

	err := utils.BindFlags(
		v, cmd,
		historyDirFlag, allowMixedRollbackFlag, consts.DirFlag,
		changelogFileFlag, tagFlag, yesFlag,
	)
	if err != nil {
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
		tag := v.GetString(tagFlag)

		// Fallback: read version from changelog.yml if --tag not provided.
		if tag == "" {
			tag = resolveTagFromChangelog(migrationDir, changelogFile)
			if tag != "" {
				logger.Info("Using tag from changelog.yml", "tag", tag)
			}
		}

		autoYes := v.GetBool(yesFlag)

		// Fail fast before opening a DB connection if there's no way to
		// confirm: without -y on a closed stdin the prompt silently returns
		// the false default and cancels the apply, which looks like
		// "nothing happened" in scripts and CI.
		if !autoYes {
			fi, statErr := os.Stdin.Stat()
			if statErr != nil || (fi.Mode()&os.ModeCharDevice) == 0 {
				return errors.New("apply requires confirmation; pass --yes/-y for non-interactive use")
			}
		}

		pool, err := pgxpool.New(ctx, v.GetString(consts.DSNFlag))
		if err != nil {
			return fmt.Errorf("failed to connect to database: %w", err)
		}
		defer pool.Close()

		repo := migraine.NewRepo(pool)

		err = repo.CreateMigraineRevisionsTable(ctx)
		if err != nil {
			return fmt.Errorf("failed to ensure revisions table exists: %w", err)
		}

		var confirmFunc changelogtodb.PromptFunc[bool]
		if autoYes {
			confirmFunc = func(_ context.Context) bool { return true }
		} else {
			confirmPrompt := prompt.New(
				prompt.WithMessage[bool]("Do you want to apply these migrations? [y/N]: "),
				prompt.WithChallenge(func(s string) bool {
					return slices.Contains([]string{"y", "yes"}, strings.TrimSpace(strings.ToLower(s)))
				}),
			)
			confirmFunc = confirmPrompt.Prompt
		}

		uc := applyuc.New(
			applyuc.WithRepo(repo),
			applyuc.WithMigrationDir(migrationDir),
			applyuc.WithChangelogFile(changelogFile),
			applyuc.WithTag(tag),
			applyuc.WithHistoryDir(v.GetString(historyDirFlag)),
			applyuc.WithAllowMixedRollbackSources(v.GetBool(allowMixedRollbackFlag)),
			applyuc.WithConfirmFunc(confirmFunc),
			applyuc.WithLogger(logger),
			// The integrity report goes where the command's own output goes, so a
			// test can capture it and a redirect catches it.
			applyuc.WithOutput(cmd.OutOrStdout()),
		)

		return uc.Execute(ctx)
	}
}

// resolveTagFromChangelog reads the version field from changelog.yml using
// the same strict schema as the rest of apply, so a malformed catalogue never
// yields a deploy tag that the integrity check will later reject.
func resolveTagFromChangelog(migrationDir, changelogFile string) string {
	var c domains.Changelog

	parsed, err := c.ReadFrom(filepath.Join(migrationDir, changelogFile))
	if err != nil {
		return ""
	}

	return parsed.Version
}
