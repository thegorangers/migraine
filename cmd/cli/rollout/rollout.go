package rollout

import (
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/cmd/cli/rollout/undo"
)

// NewCommand creates the rollout command with subcommands.
func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   "rollout",
		Short: "Manage migration rollouts (k8s-style)",
		Long: `Rollout commands for managing migrations in a Kubernetes-style.

Available subcommands:
  undo - Rollback all migrations from database`,
	}

	// Add subcommands
	undoCmd, err := undo.NewCommand(v)
	if err != nil {
		return nil, err
	}
	cmd.AddCommand(undoCmd)

	return cmd, nil
}
