//go:build integration

package apply_test

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/downsource"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/apply"
	"github.com/thegorangers/migraine/internal/utils"
)

func TestApplyCancelLeavesTrackingTablesAbsent(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)

	prompted := false
	err := apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(confirmationDir(t, "next")),
		apply.WithTag("v1.0.0"),
		apply.WithConfirmFunc(func(context.Context) bool {
			prompted = true

			return false
		}),
		apply.WithLogger(discardApplyLogger()),
		apply.WithOutput(io.Discard),
	).Execute(ctx)

	require.NoError(t, err)
	assert.True(t, prompted, "the pending plan must be shown before cancelling")
	assert.False(t, tableExists(t, repo, "migraine_revisions"), "cancel must not create migraine_revisions")
	assert.False(t, tableExists(t, repo, "migraine_repair_operations"), "cancel must not create migraine_repair_operations")
	assert.False(t, tableExists(t, repo, "t0001_init"), "cancel must not run migration SQL")
}

func TestApplyNoOpDoesNotBaselineOrWrite(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	upSQL := "CREATE TABLE t0001_init (id int);\n"
	upNext := "CREATE TABLE t0002_next (id int);\n"
	require.NoError(t, repo.InsertRevision(ctx, &revisions.InsertRevisionParams{
		Tag:      "",
		Name:     "0001_init",
		Checksum: utils.CalcH2([]byte(upSQL)),
	}))
	require.NoError(t, repo.InsertRevision(ctx, &revisions.InsertRevisionParams{
		Tag:      "v1.0.0",
		Name:     "0002_next",
		Checksum: utils.CalcH2([]byte(upNext)),
	}))

	prompted := false
	err := apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(confirmationDir(t, "next")),
		apply.WithTag("v1.0.0"),
		apply.WithConfirmFunc(func(context.Context) bool {
			prompted = true

			return true
		}),
		apply.WithLogger(discardApplyLogger()),
		apply.WithOutput(io.Discard),
	).Execute(ctx)

	require.NoError(t, err)
	assert.False(t, prompted, "an up-to-date database has no plan to confirm")

	var tag string
	require.NoError(t, p.QueryRow(ctx,
		"SELECT tag FROM migraine_revisions WHERE name = '0001_init'").Scan(&tag))
	assert.Empty(t, tag, "a no-op run must not baseline untagged revisions")
}

func TestApplyAcceptInitializesSchemaAndApplies(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)

	err := apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(confirmationDir(t, "next")),
		apply.WithTag("v1.0.0"),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
		apply.WithLogger(discardApplyLogger()),
		apply.WithOutput(io.Discard),
	).Execute(ctx)

	require.NoError(t, err)
	assert.True(t, tableExists(t, repo, "migraine_revisions"))
	assert.True(t, tableExists(t, repo, "migraine_repair_operations"))
	assert.True(t, tableExists(t, repo, "t0001_init"))
	assert.True(t, tableExists(t, repo, "t0002_next"))
	assert.Equal(t, 1, activeRevisionCount(t, repo, "0001_init"))
	assert.Equal(t, 1, activeRevisionCount(t, repo, "0002_next"))
}

func TestApplyRollbackPreflightFailureSkipsSchemaWrites(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	down := "DROP TABLE t0002_extra;"
	require.NoError(t, repo.InsertRevision(ctx, &revisions.InsertRevisionParams{
		Tag:      "v1.0.0",
		Name:     "0001_init",
		Checksum: "h2:init",
		DownSql:  &down,
	}))
	// An empty recorded down SQL with no archived file makes rollback preflight
	// fail after confirmation, before any rollback SQL can run.
	require.NoError(t, repo.InsertRevision(ctx, &revisions.InsertRevisionParams{
		Tag:      "v1.1.0",
		Name:     "0002_extra",
		Checksum: "h2:extra",
	}))
	// Drop the repair table so we can detect whether the beforeApply schema
	// initialization ran despite the failed rollback preflight.
	_, err := p.Exec(ctx, "DROP TABLE migraine_repair_operations;")
	require.NoError(t, err)

	err = apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(confirmationDir(t)),
		apply.WithTag("v1.0.0"),
		apply.WithHistoryDir(t.TempDir()),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
		apply.WithLogger(discardApplyLogger()),
		apply.WithOutput(io.Discard),
	).Execute(ctx)

	require.ErrorIs(t, err, downsource.ErrNoRollback)
	assert.False(t, tableExists(t, repo, "migraine_repair_operations"),
		"failed rollback preflight must not create or alter tracking/repair schema")
	assert.Equal(t, 1, activeRevisionCount(t, repo, "0002_extra"), "failed preflight must not roll back revisions")
}

func TestRepositoryReadsTreatMissingTablesAsEmpty(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)

	state, err := repo.GetRevisions(ctx)
	require.NoError(t, err)
	require.NotNil(t, state)
	assert.Empty(t, state.Revisions)

	newer, err := repo.GetRevisionsNewerThanTag(ctx, "v1.0.0")
	require.NoError(t, err)
	assert.Empty(t, newer)

	tags, err := repo.ListActiveTags(ctx)
	require.NoError(t, err)
	assert.Empty(t, tags)

	ops, err := repo.ListRepairOperations(ctx)
	require.NoError(t, err)
	assert.Empty(t, ops)
}
