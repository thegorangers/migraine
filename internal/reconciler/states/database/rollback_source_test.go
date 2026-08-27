//go:build integration

package database_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/reconciler/states/database"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
)

func setup(t *testing.T) (*pgxpool.Pool, *migraine.Repo) {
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

	repo := migraine.NewRepo(pool)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	return pool, repo
}

func tableExists(t *testing.T, pool *pgxpool.Pool, name string) bool {
	t.Helper()

	var exists bool
	require.NoError(t, pool.QueryRow(context.Background(),
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = $1)", name,
	).Scan(&exists))

	return exists
}

// The archived catalogue holds the file that went through review; the
// snapshot was frozen when the migration was applied. When both exist, the
// file is what runs — which is only observable if they differ.
func TestRollbackMigration_PrefersTheArchivedCatalogue(t *testing.T) {
	ctx := context.Background()
	pool, repo := setup(t)

	_, err := pool.Exec(ctx, "CREATE TABLE from_history (id int); CREATE TABLE from_snapshot (id int);")
	require.NoError(t, err)

	snapshot := "DROP TABLE from_snapshot;"
	require.NoError(t, repo.InsertRevision(ctx, &revisions.InsertRevisionParams{
		Tag: "v1", Name: "0001_probe", Checksum: "h2:probe", DownSql: &snapshot,
	}))

	history := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(history, "v0.1.0"), 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(history, "v0.1.0", "0001_probe.down.sql"),
		[]byte("DROP TABLE from_history;\n"), 0o600))

	provider := database.NewStateProvider(repo, t.TempDir(), slog.New(slog.DiscardHandler),
		database.WithHistoryDir(history))

	//nolint:exhaustruct
	mig := &domains.Migration{Name: "0001_probe"}
	require.NoError(t, provider.RollbackMigration(ctx, "v1", mig))

	require.False(t, tableExists(t, pool, "from_history"), "the archived file should have run")
	require.True(t, tableExists(t, pool, "from_snapshot"), "the snapshot should not have run")
}

// With no archive mounted — a local run, or an operator that never saw this
// version — the snapshot is what is left, and behaviour is unchanged.
func TestRollbackMigration_FallsBackToSnapshot(t *testing.T) {
	ctx := context.Background()
	pool, repo := setup(t)

	_, err := pool.Exec(ctx, "CREATE TABLE from_snapshot (id int);")
	require.NoError(t, err)

	snapshot := "DROP TABLE from_snapshot;"
	require.NoError(t, repo.InsertRevision(ctx, &revisions.InsertRevisionParams{
		Tag: "v1", Name: "0001_probe", Checksum: "h2:probe", DownSql: &snapshot,
	}))

	provider := database.NewStateProvider(repo, t.TempDir(), slog.New(slog.DiscardHandler))

	//nolint:exhaustruct
	mig := &domains.Migration{Name: "0001_probe"}
	require.NoError(t, provider.RollbackMigration(ctx, "v1", mig))

	require.False(t, tableExists(t, pool, "from_snapshot"))
}
