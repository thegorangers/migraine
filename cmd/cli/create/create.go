package create

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/rogpeppe/go-internal/semver"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/usecases/create"
	"github.com/thegorangers/migraine/internal/utils/prompt"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

const (
	changelogFileFlag = "changelog"
)

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "create"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Create a new migration",
		RunE:  runE(v),
	}

	cmd.Flags().StringP(datastruct.NameFlag, "n", "", "Name of the migration, e.g. 'create_users_table'")
	cmd.Flags().StringP(datastruct.DirFlag, "d", datastruct.DefaultMigrationDir, "Target directory where migration files will be created")
	cmd.Flags().String(datastruct.ChangeSetFlag, datastruct.DefaultChangeSet, "Change set identifier (e.g. version or feature name); used for group related migrations")
	cmd.Flags().String(changelogFileFlag, "changelog.yml", "Changelog file name")

	if err := v.BindPFlag(datastruct.NameFlag, cmd.Flags().Lookup(datastruct.NameFlag)); err != nil {
		return nil, err
	}

	if err := v.BindPFlag(datastruct.DirFlag, cmd.Flags().Lookup(datastruct.DirFlag)); err != nil {
		return nil, err
	}

	if err := v.BindPFlag(datastruct.ChangeSetFlag, cmd.Flags().Lookup(datastruct.ChangeSetFlag)); err != nil {
		return nil, err
	}

	if err := v.BindPFlag(changelogFileFlag, cmd.Flags().Lookup(changelogFileFlag)); err != nil {
		return nil, err
	}

	return cmd, nil
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		logger := slog.Default()

		nameAnswer := prompt.New(
			prompt.WithMessage[string]("What do you name the migration file?"),
			prompt.WithDefaultValue(v.GetString(datastruct.NameFlag)),
			prompt.WithChallenge(sanitizeString),
		)

		dirAnswer := prompt.New(
			prompt.WithMessage[string]("What do you name the migration directory? ["+datastruct.DefaultMigrationDir+"]: "),
			prompt.WithDefaultValue(v.GetString(datastruct.DirFlag)),
			prompt.WithChallenge(sanitizeString),
		)

		changeSetAnswer := prompt.New(
			prompt.WithMessage[string]("What do you version of migration?"),
			prompt.WithDefaultValue(v.GetString(datastruct.ChangeSetFlag)),
			prompt.WithChallenge(func(s string) string {
				if s == datastruct.EmptyString || s == datastruct.DefaultChangeSet {
					return datastruct.DefaultChangeSet
				}

				if !semver.IsValid(s) {
					logger.WarnContext(ctx, "change-set isn't semver")
				}

				return sanitizeString(s)
			}),
		)

		uc := create.New(
			create.WithMigrationDir(dirAnswer.Get(ctx)),
			create.WithMigrationName(nameAnswer.Prompt(ctx)),
			create.WithChangelogFile(v.GetString(changelogFileFlag)),
			create.WithTargetChangeSet(changeSetAnswer.Prompt(ctx)),
			create.WithLogger(logger),
		)

		if err := uc.Execute(ctx); err != nil {
			return err
		}

		return nil
	}
}

func sanitizeString(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(strings.ToLower(s)), " ", "_")
}
