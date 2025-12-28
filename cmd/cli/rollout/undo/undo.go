package undo

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/rollout"
	"github.com/thegorangers/migraine/internal/utils/prompt"
)

// NewCommand creates the rollout undo command.
func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   "undo",
		Short: "Rollback all migrations from database (k8s-style rollout undo)",
		Long: `Undo performs a complete rollback of all migrations from the database.

This is similar to 'kubectl rollout undo' in Kubernetes - it reverts all changes
by executing down migrations in reverse order.

Warning: This will remove ALL migrations from the database!`,
		RunE: runE(v),
	}

	cmd.Flags().StringP(datastruct.DirFlag, "d", datastruct.DefaultMigrationDir, "Directory containing migrations")

	err := v.BindPFlag(datastruct.DirFlag, cmd.Flags().Lookup(datastruct.DirFlag))
	if err != nil {
		return nil, err
	}

	return cmd, nil
}

func runE(v *viper.Viper) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		logger := slog.Default()

		migrationDir := v.GetString(datastruct.DirFlag)

		pool, err := pgxpool.New(ctx, v.GetString(datastruct.DSNFlag))
		if err != nil {
			return fmt.Errorf("failed to connect to database: %w", err)
		}
		defer pool.Close()

		repo := migraine.NewRepo(pool)

		confirmPrompt := prompt.New(
			prompt.WithMessage[bool]("Do you want to rollback ALL migrations? This cannot be undone! [y/N]: "),
			prompt.WithChallenge(func(s string) bool {
				return slices.Contains([]string{"y", "yes"}, strings.TrimSpace(strings.ToLower(s)))
			}),
		)

		uc := rollout.New(
			rollout.WithRepo(repo),
			rollout.WithMigrationDir(migrationDir),
			rollout.WithConfirmFunc(confirmPrompt.Prompt),
			rollout.WithLogger(logger),
		)

		return uc.Execute(ctx)
	}
}
