package create

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/app"
)

func NewCommand(_ context.Context, _ *viper.Viper, _ *app.App) (*cobra.Command, error) {
	const commandName = "create"

	// TODO @e4t4g - see: https://github.com/thegorangers/migraine/issues/6
	// nolint: exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Create a new migration",
		RunE: func(_ *cobra.Command, _ []string) error {
			// TODO implement me
			return nil
		},
	}

	return cmd, nil
}
