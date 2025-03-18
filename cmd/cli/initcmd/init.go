package initcmd

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/app"
	"github.com/thegorangers/migraine/internal/config"
	"github.com/thegorangers/migraine/internal/datastruct"
)

func NewCommand(ctx context.Context, v *viper.Viper, migraine *app.App) (*cobra.Command, error) {
	const commandName = "init"

	// TODO @akalmyk - see: https://github.com/thegorangers/migraine/issues/5
	// nolint: exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Init the migraine",
		RunE: func(_ *cobra.Command, _ []string) error {
			return runInit(ctx, v, migraine)
		},
	}

	return cmd, nil
}

func runInit(ctx context.Context, v *viper.Viper, migraine *app.App) error {
	if err := config.ProcessConfig(v); err != nil {
		return err
	}

	if _, err := migraine.Storages.Migraine.CreateInitTable(ctx, v.GetString(datastruct.DSNFlag)); err != nil {
		return err
	}

	return nil
}
