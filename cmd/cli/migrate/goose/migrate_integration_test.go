//go:build integration

package goose

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/domains"
	gooserepo "github.com/thegorangers/migraine/internal/repositories/goose"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/apply"
)

func TestMigrateGooseFreshApplyAndRollbackIntegration(t *testing.T) {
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

	// Simulate a database where goose already applied 00001_create_users.sql,
	// while 00002_add_users_email_index.sql is still pending.
	_, err = pool.Exec(ctx, `CREATE TABLE goose_db_version (
        id SERIAL PRIMARY KEY,
        version_id BIGINT NOT NULL,
        is_applied BOOLEAN NOT NULL,
        tstamp TIMESTAMP DEFAULT NOW()
    )`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (1, true), (2, false)")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "CREATE TABLE users (id SERIAL PRIMARY KEY, email TEXT NOT NULL)")
	require.NoError(t, err)

	migDir := t.TempDir()
	copyFixture(t, "00001_create_users.sql", migDir)
	copyFixture(t, "00002_add_users_email_index.sql", migDir)

	v := viper.New()
	v.Set(consts.DefaultMigrationDir, migDir)

	migraineRepo := migraine.NewRepo(pool)
	require.NoError(t, migrateFromGoose(ctx, v, migraineRepo, gooserepo.NewRepo(pool)))

	changelog, err := new(domains.Changelog).ReadFrom(filepath.Join(migDir, consts.ChangeLogFileName))
	require.NoError(t, err)
	require.Len(t, changelog.Revisions, 2)

	applied := changelog.Revisions[0]
	storedDown, err := migraineRepo.GetDownSQL(ctx, "", applied.Name)
	require.NoError(t, err)
	require.Equal(t, "-- +tx\nDROP TABLE users;\n", storedDown)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Fresh apply runs the pending non-transactional revision.
	require.NoError(t, apply.New(
		apply.WithRepo(migraineRepo),
		apply.WithMigrationDir(migDir),
		apply.WithHistoryDir(t.TempDir()),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
		apply.WithLogger(logger),
		apply.WithOutput(io.Discard),
	).Execute(ctx))

	assert.True(t, tableExists(t, pool, "users"))
	assert.True(t, indexExists(t, pool, "idx_users_email"))

	// Roll back the newly applied revision to the imported revision's tag,
	// using a catalogue that contains only the imported revision.
	rollbackDir := t.TempDir()
	for _, suffix := range []string{".up.sql", ".down.sql"} {
		data, rErr := os.ReadFile(filepath.Join(migDir, applied.Name+suffix))
		require.NoError(t, rErr)
		require.NoError(t, os.WriteFile(filepath.Join(rollbackDir, applied.Name+suffix), data, 0o600))
	}
	rollbackChangelog := &domains.Changelog{Revisions: changelog.Revisions[:1]}
	require.NoError(t, rollbackChangelog.WriteTo(filepath.Join(rollbackDir, consts.ChangeLogFileName)))

	require.NoError(t, apply.New(
		apply.WithRepo(migraineRepo),
		apply.WithMigrationDir(rollbackDir),
		apply.WithTag("goose_0_0_create_users"),
		apply.WithHistoryDir(t.TempDir()),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
		apply.WithLogger(logger),
		apply.WithOutput(io.Discard),
	).Execute(ctx))

	assert.False(t, indexExists(t, pool, "idx_users_email"), "rollback must drop the pending revision's index")
	assert.True(t, tableExists(t, pool, "users"), "rollback must keep the imported revision applied")

	// The DOWN snapshot captured from the applied goose row executes cleanly.
	require.NoError(t, migraineRepo.RollbackMigrationFromFile(ctx, "", applied, storedDown))
	assert.False(t, tableExists(t, pool, "users"))
}

func tableExists(t *testing.T, pool *pgxpool.Pool, name string) bool {
	t.Helper()

	var exists bool
	require.NoError(t, pool.QueryRow(context.Background(),
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = $1)", name,
	).Scan(&exists))

	return exists
}

func indexExists(t *testing.T, pool *pgxpool.Pool, name string) bool {
	t.Helper()

	var exists bool
	require.NoError(t, pool.QueryRow(context.Background(),
		"SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = $1)", name,
	).Scan(&exists))

	return exists
}
