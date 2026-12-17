//go:build integration

package migraine_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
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

func TestCompleteAndAbortRepairOperation(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)
	repo := migraine.NewRepo(pool)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	// Unknown UUIDs must fail without touching either table.
	require.ErrorIs(t, repo.CompleteRepairOperation(ctx, uuid.New()), migraine.ErrRepairOperationNotFound)
	require.ErrorIs(t, repo.AbortRepairOperation(ctx, uuid.New()), migraine.ErrRepairOperationNotFound)
	_, err := repo.GetRepairOperation(ctx, uuid.New())
	require.ErrorIs(t, err, migraine.ErrRepairOperationNotFound)

	// UP completed: inserts the active revision with saved checksum and down_sql.
	upID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        upID,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1.2.0",
		Name:      "0002_concurrent_up",
		Checksum:  "h2:up-checksum",
		DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;",
	}))
	require.NoError(t, repo.CompleteRepairOperation(ctx, upID))

	_, err = repo.GetRepairOperation(ctx, upID)
	require.ErrorIs(t, err, migraine.ErrRepairOperationNotFound)

	var tag, checksum string
	var downSQL *string
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT tag, checksum, down_sql FROM migraine_revisions WHERE name = $1 AND deleted_at IS NULL",
		"0002_concurrent_up",
	).Scan(&tag, &checksum, &downSQL))
	require.Equal(t, "v1.2.0", tag)
	require.Equal(t, "h2:up-checksum", checksum)
	require.NotNil(t, downSQL)
	require.Equal(t, "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;", *downSQL)

	// Repeating completion for the consumed UUID is rejected, not duplicated.
	require.ErrorIs(t, repo.CompleteRepairOperation(ctx, upID), migraine.ErrRepairOperationNotFound)

	// UP not-completed: only removes the marker.
	upAbortID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        upAbortID,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1.2.0",
		Name:      "0003_aborted_up",
		Checksum:  "h2:aborted-up",
	}))
	require.NoError(t, repo.AbortRepairOperation(ctx, upAbortID))
	_, err = repo.GetRepairOperation(ctx, upAbortID)
	require.ErrorIs(t, err, migraine.ErrRepairOperationNotFound)
	require.Zero(t, activeRevisionCount(t, pool, "0003_aborted_up"))

	// DOWN completed: soft-deletes the active revision.
	require.NoError(t, repo.InsertRevision(ctx, insertParams("0004_concurrent_down", "DROP INDEX CONCURRENTLY IF EXISTS idx_down;")))
	downID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        downID,
		Direction: migraine.RepairDirectionDown,
		Tag:       "v1.2.0",
		Name:      "0004_concurrent_down",
		Checksum:  "h2:down-checksum",
	}))
	require.NoError(t, repo.CompleteRepairOperation(ctx, downID))
	_, err = repo.GetRepairOperation(ctx, downID)
	require.ErrorIs(t, err, migraine.ErrRepairOperationNotFound)
	require.Zero(t, activeRevisionCount(t, pool, "0004_concurrent_down"))

	// DOWN not-completed: keeps the active revision.
	require.NoError(t, repo.InsertRevision(ctx, insertParams("0005_kept_down", "DROP INDEX CONCURRENTLY IF EXISTS idx_kept;")))
	downAbortID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        downAbortID,
		Direction: migraine.RepairDirectionDown,
		Tag:       "v1.2.0",
		Name:      "0005_kept_down",
	}))
	require.NoError(t, repo.AbortRepairOperation(ctx, downAbortID))
	_, err = repo.GetRepairOperation(ctx, downAbortID)
	require.ErrorIs(t, err, migraine.ErrRepairOperationNotFound)
	require.Equal(t, 1, activeRevisionCount(t, pool, "0005_kept_down"))
}

func TestCompleteRepairOperationIsIdempotentAfterCrash(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)
	repo := migraine.NewRepo(pool)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	// Crash window after UP revision INSERT committed but before marker DELETE.
	require.NoError(t, repo.InsertRevision(ctx, insertParams("0006_crash_up", "DROP INDEX CONCURRENTLY IF EXISTS idx_crash_up;")))
	upID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        upID,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1",
		Name:      "0006_crash_up",
		Checksum:  "h2:0006_crash_up",
		DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_crash_up;",
	}))
	require.NoError(t, repo.CompleteRepairOperation(ctx, upID))
	_, err := repo.GetRepairOperation(ctx, upID)
	require.ErrorIs(t, err, migraine.ErrRepairOperationNotFound)
	require.Equal(t, 1, activeRevisionCount(t, pool, "0006_crash_up"),
		"already-booked UP revision must not be inserted a second time")

	// Crash window after DOWN soft-delete committed but before marker DELETE.
	require.NoError(t, repo.InsertRevision(ctx, insertParams("0007_crash_down", "DROP INDEX CONCURRENTLY IF EXISTS idx_crash_down;")))
	require.NoError(t, repo.SoftDeleteRevisionByName(ctx, "0007_crash_down"))
	downID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        downID,
		Direction: migraine.RepairDirectionDown,
		Tag:       "v1",
		Name:      "0007_crash_down",
	}))
	require.NoError(t, repo.CompleteRepairOperation(ctx, downID))
	_, err = repo.GetRepairOperation(ctx, downID)
	require.ErrorIs(t, err, migraine.ErrRepairOperationNotFound)
	require.Zero(t, activeRevisionCount(t, pool, "0007_crash_down"))
}

func TestCompleteRepairOperationRollsBackMarkerOnBookkeepingFailure(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)
	repo := migraine.NewRepo(pool)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	// Fail the revision INSERT inside the resolution transaction; the marker
	// deleted at the start of that transaction must be restored on rollback.
	_, err := pool.Exec(ctx, `
CREATE FUNCTION fail_repair_revision_insert() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'injected revision bookkeeping failure';
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER fail_repair_revision_insert BEFORE INSERT ON migraine_revisions
    FOR EACH ROW EXECUTE FUNCTION fail_repair_revision_insert();`)
	require.NoError(t, err)

	upID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        upID,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1",
		Name:      "0009_rollback",
		Checksum:  "h2:0009_rollback",
	}))

	require.Error(t, repo.CompleteRepairOperation(ctx, upID))

	op, err := repo.GetRepairOperation(ctx, upID)
	require.NoError(t, err, "failed bookkeeping must roll back the marker deletion")
	require.Equal(t, "0009_rollback", op.Name)
	require.Zero(t, activeRevisionCount(t, pool, "0009_rollback"))
}

func activeRevisionCount(t *testing.T, pool *pgxpool.Pool, name string) int {
	t.Helper()

	var count int
	require.NoError(t, pool.QueryRow(context.Background(),
		"SELECT count(*) FROM migraine_revisions WHERE name = $1 AND deleted_at IS NULL", name).Scan(&count))

	return count
}
