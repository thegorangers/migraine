//go:build integration

package migraine_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
)

func insertParams(name, downSQL string) *revisions.InsertRevisionParams {
	return &revisions.InsertRevisionParams{
		Tag:      "v1",
		Name:     name,
		Checksum: "h2:" + name,
		DownSql:  &downSQL,
	}
}

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	ctx := context.Background()

	pg, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("migraine_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pg.Terminate(ctx) })

	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	return pool
}

// A rollback must leave the schema and the bookkeeping in agreement, the way
// an apply already does. If the down SQL commits but the revision row stays
// active, the next run replays the same down SQL — and a DROP without
// IF EXISTS then fails forever, with no way forward.
func TestRollbackMigrationFromFile_IsAtomic(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)
	repo := migraine.NewRepo(pool)

	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	_, err := pool.Exec(ctx, "CREATE TABLE victim (id int);")
	require.NoError(t, err)

	require.NoError(t, repo.InsertRevision(ctx, insertParams("0001_victim", "DROP TABLE victim;")))

	//nolint:exhaustruct
	mig := &domains.Migration{Name: "0001_victim"}

	// The bookkeeping half is made to fail by dropping the table it writes to
	// out from under the call: whatever the down SQL did must not survive.
	_, err = pool.Exec(ctx, "ALTER TABLE migraine_revisions RENAME TO migraine_revisions_hidden;")
	require.NoError(t, err)

	err = repo.RollbackMigrationFromFile(ctx, "", mig, "DROP TABLE victim;")
	require.Error(t, err, "bookkeeping failure must surface")

	_, err = pool.Exec(ctx, "ALTER TABLE migraine_revisions_hidden RENAME TO migraine_revisions;")
	require.NoError(t, err)

	var exists bool
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'victim')",
	).Scan(&exists))

	require.True(t, exists,
		"down SQL must not stay committed when the revision row could not be updated")
}

// The rollback of a statement that cannot run in a transaction is executed
// outside one — derived from the SQL, with no changelog entry in reach.
func TestRollbackMigrationFromFile_NonTransactionalStatement(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)
	repo := migraine.NewRepo(pool)

	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	_, err := pool.Exec(ctx, "CREATE TABLE t (id int); CREATE INDEX idx ON t (id);")
	require.NoError(t, err)

	down := "DROP INDEX CONCURRENTLY IF EXISTS idx;"
	require.NoError(t, repo.InsertRevision(ctx, insertParams("0002_idx", down)))

	// The name comes from the database row; Transactional does not, because
	// changelog.yml describes the release being rolled back to and does not
	// mention this migration. Deriving from the SQL is what keeps this right.
	//nolint:exhaustruct // Transactional absent on purpose — that is the case
	mig := &domains.Migration{Name: "0002_idx"}

	require.NoError(t, repo.RollbackMigrationFromFile(ctx, "", mig, down))

	var exists bool
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = 'idx')",
	).Scan(&exists))
	require.False(t, exists, "the index should be gone")
}

// A down migration that is nothing but a comment is "rollback not written",
// not "rollback ready". Storing it makes a rollback execute the comment,
// retire the revision and report success while the schema is untouched.
func TestApplyMigrationFromFile_DoesNotStoreAPlaceholderRollback(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)
	repo := migraine.NewRepo(pool)

	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	//nolint:exhaustruct
	mig := &domains.Migration{Name: "0001_a"}

	require.NoError(t, repo.ApplyMigrationFromFile(ctx, "v1", mig,
		"CREATE TABLE a (id int);\n",
		"-- SQL migration goes here\n",
	))

	var stored *string
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT down_sql FROM migraine_revisions WHERE name = '0001_a'",
	).Scan(&stored))

	require.Nil(t, stored, "a placeholder must not be recorded as a rollback")
}
