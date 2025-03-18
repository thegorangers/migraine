package lint

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewCommand(_ context.Context, _ *viper.Viper) (*cobra.Command, error) {
	const commandName = "lint"

	// TODO @apologiz - see: https://github.com/thegorangers/migraine/issues/7
	// nolint: exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Check migrations",
		RunE: func(_ *cobra.Command, _ []string) error {
			// TODO implement me

			return nil
		},
	}

	return cmd, nil
}
