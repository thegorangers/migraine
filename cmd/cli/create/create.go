package create

import (
	"log/slog"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/usecases/create"
	"github.com/thegorangers/migraine/internal/utils"
	"github.com/thegorangers/migraine/internal/utils/prompt"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

const (
	changelogFileFlag = "changelog"
	folderFlag        = "folder"
)

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "create"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Create a new migration",
		RunE:  runE(v),
	}

	cmd.Flags().StringP(consts.NameFlag, "n", "", "Name of the migration, e.g. 'create_users_table'")
	cmd.Flags().StringP(consts.DirFlag, "d", consts.DefaultMigrationDir, "Target directory where migration files will be created")
	cmd.Flags().String(changelogFileFlag, "changelog.yml", "Changelog file name")
	cmd.Flags().String(folderFlag, "", "Subfolder within migrations directory for visual organization")

	if err := utils.BindFlags(v, cmd, consts.NameFlag, consts.DirFlag, changelogFileFlag, folderFlag); err != nil {
		return nil, err
	}

	return cmd, nil
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()

		logger := slog.Default()

		nameAnswer := prompt.New(
			prompt.WithMessage[string]("What do you name the migration file?"),
			prompt.WithDefaultValue(v.GetString(consts.NameFlag)),
			prompt.WithChallenge(utils.SanitizeString),
		)

		dirAnswer := prompt.New(
			prompt.WithMessage[string]("What do you name the migration directory? ["+consts.DefaultMigrationDir+"]: "),
			prompt.WithDefaultValue(v.GetString(consts.DirFlag)),
			prompt.WithChallenge(utils.SanitizeString),
		)

		uc := create.New(
			create.WithMigrationDir(dirAnswer.Get(ctx)),
			create.WithMigrationName(nameAnswer.Prompt(ctx)),
			create.WithChangelogFile(v.GetString(changelogFileFlag)),
			create.WithFolder(v.GetString(folderFlag)),
			create.WithLogger(logger),
		)

		if err := uc.Execute(ctx); err != nil {
			return err
		}

		return nil
	}
}
