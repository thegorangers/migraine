package initcmd

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewCommand(_ context.Context, _ *viper.Viper) (*cobra.Command, error) {
	const commandName = "init"

	// TODO @akalmyk - see: https://github.com/thegorangers/migraine/issues/5
	//nolint: exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Init the migraine",
		RunE: func(_ *cobra.Command, _ []string) error {
			// TODO implement me
			return nil
		},
	}

	return cmd, nil
}
