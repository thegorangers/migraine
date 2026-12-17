//go:build integration

package migraine_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/repositories/migraine"
)

func TestRepairOperationsLifecycle(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)
	repo := migraine.NewRepo(pool)

	// Bootstrapping the revisions table must also bootstrap the repair journal.
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	ops, err := repo.ListRepairOperations(ctx)
	require.NoError(t, err)
	require.Empty(t, ops)

	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1.2.0",
		Name:      "0002_concurrent_up",
		Checksum:  "h2:up-checksum",
		DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;",
	}))

	downID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        downID,
		Direction: migraine.RepairDirectionDown,
		Tag:       "v1.1.0",
		Name:      "0001_concurrent_down",
		Checksum:  "h2:down-checksum",
	}))

	require.Error(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		Direction: "sideways",
		Name:      "0003_invalid",
	}), "only up and down directions are valid")

	ops, err = repo.ListRepairOperations(ctx)
	require.NoError(t, err)
	require.Len(t, ops, 2)
	require.NotEqual(t, uuid.Nil, ops[0].ID)
	require.Equal(t, migraine.RepairDirectionUp, ops[0].Direction)
	require.Equal(t, "v1.2.0", ops[0].Tag)
	require.Equal(t, "0002_concurrent_up", ops[0].Name)
	require.Equal(t, "h2:up-checksum", ops[0].Checksum)
	require.Equal(t, "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;", ops[0].DownSQL)
	require.False(t, ops[0].CreatedAt.IsZero())

	require.Equal(t, downID, ops[1].ID)
	require.Equal(t, migraine.RepairDirectionDown, ops[1].Direction)
	require.Empty(t, ops[1].DownSQL)

	// Finishing an unknown id is an idempotent no-op.
	require.NoError(t, repo.FinishRepairOperation(ctx, uuid.New()))
	require.NoError(t, repo.FinishRepairOperation(ctx, ops[0].ID))

	ops, err = repo.ListRepairOperations(ctx)
	require.NoError(t, err)
	require.Len(t, ops, 1)
	require.Equal(t, downID, ops[0].ID)

	require.NoError(t, repo.FinishRepairOperation(ctx, downID))
	ops, err = repo.ListRepairOperations(ctx)
	require.NoError(t, err)
	require.Empty(t, ops)
}
