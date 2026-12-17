//go:build integration

package migraine_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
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

func TestAbortRepairOperationReconcilesCommittedBookkeeping(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)
	repo := migraine.NewRepo(pool)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	// UP after committed bookkeeping: SQL and revision INSERT committed, the
	// operator manually undid the SQL and confirmed not-completed. The stale
	// active revision must be soft-deleted together with removing the marker.
	upDown := "DROP INDEX CONCURRENTLY IF EXISTS idx_abort_up;"
	require.NoError(t, repo.InsertRevision(ctx, insertParams("0010_abort_up", upDown)))
	upID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        upID,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1",
		Name:      "0010_abort_up",
		Checksum:  "h2:0010_abort_up",
		DownSQL:   upDown,
	}))
	require.Equal(t, 1, activeRevisionCount(t, pool, "0010_abort_up"))

	require.NoError(t, repo.AbortRepairOperation(ctx, upID))
	_, err := repo.GetRepairOperation(ctx, upID)
	require.ErrorIs(t, err, migraine.ErrRepairOperationNotFound)
	require.Zero(t, activeRevisionCount(t, pool, "0010_abort_up"))

	var softDeleted int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM migraine_revisions WHERE name = '0010_abort_up' AND deleted_at IS NOT NULL",
	).Scan(&softDeleted))
	require.Equal(t, 1, softDeleted)

	// Repeating abort on the consumed marker is rejected and changes nothing.
	require.ErrorIs(t, repo.AbortRepairOperation(ctx, upID), migraine.ErrRepairOperationNotFound)
	require.Zero(t, activeRevisionCount(t, pool, "0010_abort_up"))

	// UP before any bookkeeping: abort stays a clean marker-only removal.
	upNoBookID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        upNoBookID,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1",
		Name:      "0011_abort_up_pending",
		Checksum:  "h2:0011_abort_up_pending",
	}))
	require.NoError(t, repo.AbortRepairOperation(ctx, upNoBookID))
	require.Zero(t, activeRevisionCount(t, pool, "0011_abort_up_pending"))

	// DOWN after committed soft-delete: the operator manually restored the DB
	// object and confirmed not-completed. The original revision row must be
	// reactivated with its original id, created_at, tag, checksum and down_sql.
	downSQL := "DROP INDEX CONCURRENTLY IF EXISTS idx_abort_down;"
	require.NoError(t, repo.InsertRevision(ctx, &revisions.InsertRevisionParams{
		Tag:      "v1.2.0",
		Name:     "0012_abort_down",
		Checksum: "h2:0012_abort_down",
		DownSql:  &downSQL,
	}))
	var origID uuid.UUID
	var origCreatedAt time.Time
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT id, created_at FROM migraine_revisions WHERE name = '0012_abort_down'",
	).Scan(&origID, &origCreatedAt))
	require.NoError(t, repo.SoftDeleteRevisionByName(ctx, "0012_abort_down"))

	downID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        downID,
		Direction: migraine.RepairDirectionDown,
		Tag:       "v1.2.0",
		Name:      "0012_abort_down",
		Checksum:  "h2:0012_abort_down",
		DownSQL:   downSQL,
	}))
	require.Zero(t, activeRevisionCount(t, pool, "0012_abort_down"))

	require.NoError(t, repo.AbortRepairOperation(ctx, downID))
	_, err = repo.GetRepairOperation(ctx, downID)
	require.ErrorIs(t, err, migraine.ErrRepairOperationNotFound)
	require.Equal(t, 1, activeRevisionCount(t, pool, "0012_abort_down"))

	var gotID uuid.UUID
	var gotTag, gotChecksum string
	var gotCreatedAt time.Time
	var gotDownSQL *string
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT id, tag, checksum, down_sql, created_at FROM migraine_revisions WHERE name = '0012_abort_down' AND deleted_at IS NULL",
	).Scan(&gotID, &gotTag, &gotChecksum, &gotDownSQL, &gotCreatedAt))
	require.Equal(t, origID, gotID)
	require.WithinDuration(t, origCreatedAt, gotCreatedAt, time.Microsecond)
	require.Equal(t, "v1.2.0", gotTag)
	require.Equal(t, "h2:0012_abort_down", gotChecksum)
	require.NotNil(t, gotDownSQL)
	require.Equal(t, downSQL, *gotDownSQL)

	// DOWN where soft-delete never happened (revision still active): abort
	// keeps the single active row without duplicating or restoring old rows.
	require.NoError(t, repo.InsertRevision(ctx, insertParams("0013_abort_down_active", downSQL)))
	downActiveID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        downActiveID,
		Direction: migraine.RepairDirectionDown,
		Tag:       "v1",
		Name:      "0013_abort_down_active",
		Checksum:  "h2:0013_abort_down_active",
	}))
	require.NoError(t, repo.AbortRepairOperation(ctx, downActiveID))
	require.Equal(t, 1, activeRevisionCount(t, pool, "0013_abort_down_active"))

	var totalRows int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM migraine_revisions WHERE name = '0013_abort_down_active'",
	).Scan(&totalRows))
	require.Equal(t, 1, totalRows)
}

func TestAbortRepairOperationRollsBackMarkerOnRestoreFailure(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)
	repo := migraine.NewRepo(pool)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	downSQL := "DROP INDEX CONCURRENTLY IF EXISTS idx_abort_fail;"
	require.NoError(t, repo.InsertRevision(ctx, insertParams("0014_abort_fail", downSQL)))
	require.NoError(t, repo.SoftDeleteRevisionByName(ctx, "0014_abort_fail"))

	_, err := pool.Exec(ctx, `
CREATE FUNCTION fail_repair_revision_restore() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'injected revision restore failure';
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER fail_repair_revision_restore BEFORE UPDATE ON migraine_revisions
    FOR EACH ROW EXECUTE FUNCTION fail_repair_revision_restore();`)
	require.NoError(t, err)

	downID := uuid.New()
	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		ID:        downID,
		Direction: migraine.RepairDirectionDown,
		Tag:       "v1",
		Name:      "0014_abort_fail",
		Checksum:  "h2:0014_abort_fail",
		DownSQL:   downSQL,
	}))

	require.Error(t, repo.AbortRepairOperation(ctx, downID))

	op, err := repo.GetRepairOperation(ctx, downID)
	require.NoError(t, err, "failed restore must roll back the marker deletion")
	require.Equal(t, "0014_abort_fail", op.Name)
	require.Zero(t, activeRevisionCount(t, pool, "0014_abort_fail"))
}

func activeRevisionCount(t *testing.T, pool *pgxpool.Pool, name string) int {
	t.Helper()

	var count int
	require.NoError(t, pool.QueryRow(context.Background(),
		"SELECT count(*) FROM migraine_revisions WHERE name = $1 AND deleted_at IS NULL", name).Scan(&count))

	return count
}
