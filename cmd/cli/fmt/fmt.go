package fmt

import (
	"fmt"
	"log/slog"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	fmtuc "github.com/thegorangers/migraine/internal/usecases/fmt"
	"github.com/thegorangers/migraine/internal/utils"
)

const CheckFlag = "check"

// NewCommand creates the `migraine fmt` command.
func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "fmt"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:           commandName,
		Short:         "Backfill h1 hashes in changelog.yml from SQL files on disk",
		Long: `Format walks migration files under --dir and rewrites changelog.yml
so the h1 hashes match what's currently on disk. Idempotent. Use --check
in CI to fail when changelog is out of sync without modifying the file.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			res, err := fmtuc.Format(cmd.Context(), v.GetString(consts.DirFlag), v.GetBool(CheckFlag), slog.Default())
			if err != nil {
				return err
			}

			for _, m := range res.Missing {
				fmt.Fprintf(cmd.ErrOrStderr(), "error: revision %q referenced in changelog.yml but .up.sql missing on disk\n", m)
			}

			// Missing revisions are a hard error in both modes — having
			// a changelog entry without the corresponding SQL file is
			// a broken state we never want to silently "format" past.
			if len(res.Missing) > 0 {
				return fmt.Errorf("%d revision(s) referenced in changelog.yml but missing on disk", len(res.Missing))
			}

			if v.GetBool(CheckFlag) {
				if len(res.Updated) > 0 {
					return fmt.Errorf("changelog out of sync: %d revision(s) need update (run \"migraine fmt\" without --check)", len(res.Updated))
				}
				fmt.Fprintln(cmd.OutOrStdout(), "Changelog up to date.")
				return nil
			}

			if len(res.Updated) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "Changelog unchanged.")
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "Updated %d revision(s): %v\n", len(res.Updated), res.Updated)
			}

			return nil
		},
	}

	cmd.Flags().Bool(CheckFlag, false, "Exit 1 if hashes would change; do not write the file")
	cmd.Flags().StringP(consts.DirFlag, "d", consts.DefaultMigrationDir, "Migrations directory")

	if err := utils.BindFlags(v, cmd, CheckFlag, consts.DirFlag); err != nil {
		return nil, err
	}

	return cmd, nil
}
