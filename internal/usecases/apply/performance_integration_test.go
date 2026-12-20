//go:build integration

package apply_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/apply"
	fmtuc "github.com/thegorangers/migraine/internal/usecases/fmt"
)

const benchmarkApplyLockKey int64 = 7392040847

// TestApplyLargeCataloguePreservesOrderAndCompleteness applies 100, 500 and
// 1000 synthetic revisions from a freshly reset schema (isolated cold apply)
// against PostgreSQL 16 and verifies that both the data rows and
// migraine_revisions preserve the exact changelog order.
func TestApplyLargeCataloguePreservesOrderAndCompleteness(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)

	for _, count := range []int{100, 500, 1000} {
		t.Run(fmt.Sprintf("revisions-%d", count), func(t *testing.T) {
			dir := writeScaleCatalogue(t, count)
			_, err := p.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;")
			require.NoError(t, err)
			start := time.Now()
			err = apply.New(
				apply.WithRepo(repo),
				apply.WithMigrationDir(dir),
				apply.WithTag("v1.0.0"),
				apply.WithOutput(io.Discard),
				apply.WithLogger(discardApplyLogger()),
			).Execute(ctx)
			elapsed := time.Since(start)
			require.NoError(t, err)
			assertScaleOrderInDB(t, p, count)
			raw, marshalErr := json.Marshal(map[string]any{
				"revisions":  count,
				"durationMs": float64(elapsed.Nanoseconds()) / 1e6,
			})
			require.NoError(t, marshalErr)
			t.Logf("PERF_CLI_SCALE %s", raw)
		})
	}
}

// TestApplyAdvisoryLockWaitCompletesWithoutKill holds the session advisory
// lock while a second apply starts, then releases it and verifies the waiting
// apply resumes and applies the full catalogue in order.
func TestApplyAdvisoryLockWaitCompletesWithoutKill(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)

	holder, err := p.Acquire(ctx)
	require.NoError(t, err)
	_, err = holder.Exec(ctx, "SELECT pg_advisory_lock($1)", benchmarkApplyLockKey)
	require.NoError(t, err)
	released := false
	// Registered after pool(t): LIFO cleanup releases the session lock before
	// p.Close() even if an assertion below fails while the contender waits.
	t.Cleanup(func() {
		if !released {
			_, _ = holder.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", benchmarkApplyLockKey)
		}
		holder.Release()
	})

	dir := writeScaleCatalogue(t, 10)
	start := time.Now()
	results := make(chan error, 1)
	go func() {
		results <- apply.New(
			apply.WithRepo(repo),
			apply.WithMigrationDir(dir),
			apply.WithTag("v1.0.0"),
			apply.WithOutput(io.Discard),
			apply.WithLogger(discardApplyLogger()),
		).Execute(ctx)
	}()

	// Confirm the contender is blocked on the advisory lock, not on SQL errors.
	// For 64-bit pg_advisory_lock(bigint), pg_locks splits the key into
	// classid/objid (key is NULL), so match the ungranted advisory lock row.
	require.Eventually(t, func() bool {
		var waiting bool
		err := p.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
		)`).Scan(&waiting)
		return err == nil && waiting
	}, 5*time.Second, 50*time.Millisecond)

	holdDuration := 3 * time.Second
	time.Sleep(holdDuration)
	_, err = holder.Exec(ctx, "SELECT pg_advisory_unlock($1)", benchmarkApplyLockKey)
	require.NoError(t, err)
	released = true

	select {
	case err := <-results:
		require.NoError(t, err)
	case <-time.After(30 * time.Second):
		require.FailNow(t, "contending apply did not finish after the advisory lock was released")
	}
	waited := time.Since(start)
	require.GreaterOrEqual(t, waited, holdDuration)
	assertScaleOrderInDB(t, p, 10)
	t.Logf("PERF_CLI_LOCK_WAIT waited=%s", waited)
}

// BenchmarkApplyLargeCatalogue measures plan+apply wall-clock time for
// 100/500/1000-revision catalogues on a clean PostgreSQL 16 schema.
func BenchmarkApplyLargeCatalogue(b *testing.B) {
	ctx := context.Background()
	pg, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("migraine_bench"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	require.NoError(b, err)
	b.Cleanup(func() { _ = pg.Terminate(ctx) })

	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	require.NoError(b, err)
	p, err := pgxpool.New(ctx, dsn)
	require.NoError(b, err)
	b.Cleanup(p.Close)
	repo := migraine.NewRepo(p)

	for _, count := range []int{100, 500, 1000} {
		b.Run(fmt.Sprintf("revisions-%d", count), func(b *testing.B) {
			dir := writeScaleCatalogue(b, count)
			for b.Loop() {
				_, err := p.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;")
				require.NoError(b, err)
				start := time.Now()
				err = apply.New(
					apply.WithRepo(repo),
					apply.WithMigrationDir(dir),
					apply.WithTag("v1.0.0"),
					apply.WithOutput(io.Discard),
					apply.WithLogger(discardApplyLogger()),
				).Execute(ctx)
				require.NoError(b, err)
				b.Logf("apply %d revisions took %s", count, time.Since(start))
			}
		})
	}
}

func writeScaleCatalogue(tb testing.TB, count int) string {
	tb.Helper()
	dir := tb.TempDir()
	for i := 1; i <= count; i++ {
		name := fmt.Sprintf("%04d_scale_%04d", i, i)
		up := fmt.Sprintf("INSERT INTO perf_scale_order (seq, revision_name) VALUES (%d, '%s');\n", i, name)
		down := fmt.Sprintf("DELETE FROM perf_scale_order WHERE seq = %d;\n", i)
		if i == 1 {
			up = "CREATE TABLE perf_scale_order (seq integer PRIMARY KEY, revision_name text NOT NULL);\n" + up
			down = "DROP TABLE perf_scale_order;\n"
		}
		require.NoError(tb, os.WriteFile(filepath.Join(dir, name+".up.sql"), []byte(up), 0o600))
		require.NoError(tb, os.WriteFile(filepath.Join(dir, name+".down.sql"), []byte(down), 0o600))
	}
	_, err := fmtuc.Format(context.Background(), dir, discardApplyLogger())
	require.NoError(tb, err)
	return dir
}

func assertScaleOrderInDB(tb testing.TB, p *pgxpool.Pool, count int) {
	tb.Helper()
	ctx := context.Background()
	rows, err := p.Query(ctx, "SELECT seq, revision_name FROM perf_scale_order ORDER BY seq")
	require.NoError(tb, err)
	defer rows.Close()

	var got []string
	for rows.Next() {
		var seq int
		var name string
		require.NoError(tb, rows.Scan(&seq, &name))
		require.Equal(tb, len(got)+1, seq)
		got = append(got, name)
	}
	require.NoError(tb, rows.Err())
	require.Len(tb, got, count)

	revRows, err := p.Query(ctx, "SELECT name FROM migraine_revisions WHERE deleted_at IS NULL ORDER BY created_at")
	require.NoError(tb, err)
	defer revRows.Close()

	idx := 0
	for revRows.Next() {
		var name string
		require.NoError(tb, revRows.Scan(&name))
		require.Equal(tb, fmt.Sprintf("%04d_scale_%04d", idx+1, idx+1), name)
		idx++
	}
	require.NoError(tb, revRows.Err())
	require.Equal(tb, count, idx)
}
