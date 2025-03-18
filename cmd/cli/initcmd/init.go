package initcmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/config"
)

func NewCommand(_ context.Context, v *viper.Viper) (*cobra.Command, error) {
	const commandName = "init"

	fmt.Printf("init NewCommand: %+v\n", v.AllSettings())

	// TODO @akalmyk - see: https://github.com/thegorangers/migraine/issues/5
	// nolint: exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Init the migraine",
		RunE: func(_ *cobra.Command, _ []string) error {
			return runInit(v)
		},
	}

	return cmd, nil
}

func runInit(v *viper.Viper) error {
	return config.ProcessConfig(v)
}
