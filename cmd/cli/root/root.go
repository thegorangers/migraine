package root

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewCommand(_ context.Context, _ *viper.Viper) (*cobra.Command, error) {
	const commandName = "migraine"

	//nolint: exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "The best medicine for migraine with migrations",
	}

	cmd.PersistentFlags().String(
		"config",
		"$HOME/migraine.yaml", // TODO
		"config file",
	)

	return cmd, nil
}
