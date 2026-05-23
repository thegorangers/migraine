package version

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	version = "dev"
	//nolint:gochecknoglobals
	commit = "none"
	//nolint:gochecknoglobals
	date = ""
)

// Format returns the version line shown by both the `version` subcommand and
// the root `--version` flag. Exported so root.NewCommand can wire the same
// string into cobra's built-in version flag.
func Format() string {
	return fmt.Sprintf("Migraine %s (git: %s) build_date: %s", version, commit, date)
}

func NewCommand(_ *viper.Viper) (*cobra.Command, error) {
	const commandName = "version"

	//nolint:exhaustruct
	return &cobra.Command{
		Use:   commandName,
		Short: "Print the migraine version",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.Println(Format())

			return nil
		},
	}, nil
}
