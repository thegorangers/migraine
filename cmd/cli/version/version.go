package version

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/app"
)

var (
	version = "dev"
	// nolint: gochecknoglobals
	commit = "none"
	// nolint: gochecknoglobals
	date = ""
)

func NewCommand(_ context.Context, _ *viper.Viper, _ *app.App) (*cobra.Command, error) {
	const commandName = "version"

	// nolint: exhaustruct
	return &cobra.Command{
		Use:   commandName,
		Short: "Print the migraine version",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.Printf("Migraine %s (git: %s) build_date: %s\n", version, commit, date)

			return nil
		},
	}, nil
}
