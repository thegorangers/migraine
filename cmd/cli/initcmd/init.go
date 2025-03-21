package initcmd

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/thegorangers/migraine/internal/app"
)

func NewCommand(migraine *app.App) (*cobra.Command, error) {
	const commandName = "init"

	// TODO @akalmyk - see: https://github.com/thegorangers/migraine/issues/5
	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Init the migraine",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runInit(cmd.Context(), migraine)
		},
	}

	return cmd, nil
}

func runInit(ctx context.Context, migraine *app.App) error {
	if err := migraine.CreateInitTable(ctx); err != nil {
		return err
	}

	return nil
}
