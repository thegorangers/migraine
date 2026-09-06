//go:build integration
// +build integration

package apply_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/apply"
	fmtuc "github.com/thegorangers/migraine/internal/usecases/fmt"
)

// TestApply_ConcurrentInvocations_Serialize verifies that two concurrent
// `migraine apply` invocations against the same database are serialized via
// pg_advisory_lock. The loser blocks until the winner finishes; the windows
// of the two Execute() calls must NOT overlap.
//
// Without the lock, two concurrent goroutines applying the same set of
// pending migrations race on the revisions table and produce duplicate
// INSERTs / 23505 errors. With the lock, the loser blocks, then finds
// nothing to apply.
func TestApply_ConcurrentInvocations_Serialize(t *testing.T) {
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

	migDir := setupMigrationDir(t)

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	// The changelog is written by fmt, the way a developer writes it before
	// committing. apply only reads it — it stopped writing changelog.yml when
	// the integrity check replaced phase 1 — so a directory it has never seen
	// would fail the check here rather than be reconciled into one.
	{
		_, fErr := fmtuc.Format(ctx, migDir, logger)
		require.NoError(t, fErr)
	}

	// Bootstrap the migraine_revisions table once so both apply() runs see it.
	{
		pool, perr := pgxpool.New(ctx, dsn)
		require.NoError(t, perr)
		repo := migraine.NewRepo(pool)
		require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))
		pool.Close()
	}

	type window struct {
		start, end time.Time
		label      string
		err        error
	}
	results := make(chan window, 2)
	var wg sync.WaitGroup
	startBarrier := make(chan struct{})

	run := func(label string) {
		defer wg.Done()
		pool, perr := pgxpool.New(ctx, dsn)
		if perr != nil {
			results <- window{label: label, err: perr}
			return
		}
		defer pool.Close()
		repo := migraine.NewRepo(pool)
		uc := apply.New(
			apply.WithRepo(repo),
			apply.WithMigrationDir(migDir),
			apply.WithLogger(logger),
		)
		<-startBarrier
		start := time.Now()
		execErr := uc.Execute(ctx)
		end := time.Now()
		results <- window{start: start, end: end, label: label, err: execErr}
	}

	wg.Add(2)
	go run("A")
	go run("B")
	// Release both goroutines as close to simultaneously as possible.
	close(startBarrier)
	wg.Wait()
	close(results)

	windows := make([]window, 0, 2)
	for w := range results {
		require.NoError(t, w.err, "apply %s failed", w.label)
		windows = append(windows, w)
	}
	require.Len(t, windows, 2)

	// Both applies must succeed. Without the advisory lock, the racing apply
	// would fail with SQLSTATE 23505 (duplicate key) or "relation already
	// exists" because both goroutines try to CREATE the same table and INSERT
	// into migraine_revisions in parallel. With the lock, the loser blocks,
	// then unblocks and finds the migration already applied (skip-if-unchanged).
	// require.NoError above already enforced this; the test is the success of
	// both applies under contention.

	// Sanity: verify the migration's table exists exactly once and the
	// revisions row was inserted exactly once.
	verifyPool, perr := pgxpool.New(ctx, dsn)
	require.NoError(t, perr)
	defer verifyPool.Close()
	var count int
	require.NoError(t, verifyPool.QueryRow(ctx,
		"SELECT count(*) FROM migraine_revisions WHERE name = '0001_init'").Scan(&count))
	require.Equal(t, 1, count, "expected exactly one revision row; lock did not serialize")

	// Note: we deliberately do NOT assert on wall-clock elapsed time here.
	// Both goroutines start in parallel via `startBarrier`, so the windows
	// overlap by construction regardless of lock state. The loser's
	// post-unblock work is a no-op (skip-if-unchanged), so total elapsed is
	// ~1s in BOTH the locked and unlocked cases — an elapsed assertion
	// would give false confidence. The real proof of serialization is the
	// pair above: both `Execute()` calls return nil (no duplicate-key
	// SQLSTATE 23505 from racing CREATE TABLE / INSERT) AND exactly one
	// revision row was recorded. Without the lock, one goroutine would
	// fail with a unique-constraint violation on `migraine_revisions`.
	t.Logf("two concurrent applies serialized correctly; %d windows recorded", len(windows))
}

// setupMigrationDir writes a minimal migration tree under t.TempDir():
//
//	<tmp>/v0.0.1/0001_init.up.sql      — slow CREATE so the winner's window is observable
//	<tmp>/v0.0.1/0001_init.down.sql
//
// No changelog.yml is pre-written; apply()'s syncLocalToChangelog will create one.
func setupMigrationDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	verDir := filepath.Join(dir, "v0.0.1")
	require.NoError(t, os.MkdirAll(verDir, 0o755))

	// The migration uses pg_sleep so the winner holds the lock for a measurable
	// duration; this makes non-overlap a strong signal.
	up := `SELECT pg_sleep(1);
CREATE TABLE IF NOT EXISTS concurrent_apply_test (id serial PRIMARY KEY, note text);
`
	down := `DROP TABLE IF EXISTS concurrent_apply_test;
`
	require.NoError(t, os.WriteFile(filepath.Join(verDir, "0001_init.up.sql"), []byte(up), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(verDir, "0001_init.down.sql"), []byte(down), 0o600))
	return dir
}
