//go:build integration

package apply_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/apply"
	fmtuc "github.com/thegorangers/migraine/internal/usecases/fmt"
	"github.com/thegorangers/migraine/internal/utils"
)

func finalizedDir(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	for name, body := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600))
	}

	_, err := fmtuc.Format(context.Background(), dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)

	return dir
}

func indexExists(t *testing.T, repo *migraine.Repo, name string) bool {
	t.Helper()

	var exists bool
	require.NoError(t, repo.QueryRow(context.Background(),
		"SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = $1)", name).Scan(&exists))

	return exists
}

func tableExists(t *testing.T, repo *migraine.Repo, name string) bool {
	t.Helper()

	var exists bool
	require.NoError(t, repo.QueryRow(context.Background(),
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = $1)", name).Scan(&exists))

	return exists
}

func activeRevisionCount(t *testing.T, repo *migraine.Repo, name string) int {
	t.Helper()

	var count int
	require.NoError(t, repo.QueryRow(context.Background(),
		"SELECT count(*) FROM migraine_revisions WHERE name = $1 AND deleted_at IS NULL", name).Scan(&count))

	return count
}

// An existing repair marker must stop both forward and rollback runs right
// after the advisory lock — before integrity checks, planning or any SQL.
func TestApplyBlocksWhenRepairRequired(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	record(t, repo, "v1.0.0", "t0001_done")
	_, err := p.Exec(ctx, "CREATE TABLE t0001_done (id int);")
	require.NoError(t, err)

	dir := finalizedDir(t, map[string]string{
		"t0001_done.up.sql": "CREATE TABLE t0001_done (id int);\n",
		"t0002_next.up.sql": "CREATE TABLE t0002_next (id int);\n",
	})

	require.NoError(t, repo.BeginRepairOperation(ctx, migraine.RepairOperation{
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1.0.0",
		Name:      "0003_stuck",
		Checksum:  "h2:stuck",
	}))

	var out bytes.Buffer
	uc := apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(dir),
		apply.WithTag("v1.0.0"),
		apply.WithOutput(&out),
	)

	err = uc.Execute(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "migraine repair list")
	require.Empty(t, out.String(), "a blocked apply must not even render an execution plan")
	require.False(t, tableExists(t, repo, "t0002_next"), "no migration SQL may run while a repair marker exists")
	require.Zero(t, activeRevisionCount(t, repo, "t0002_next"))

	// A rollback request is an apply invocation too and hits the same guard.
	err = apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(dir),
		apply.WithTag("v0.9.0"),
		apply.WithOutput(io.Discard),
	).Execute(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "migraine repair list")
}

// Non-transactional SQL commits on its own. If the process or the revision
// INSERT fails afterwards, a durable marker must remain and block blind retry.
func TestNonTransactionalApplyLeavesRepairMarkerOnAmbiguousFailure(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	_, err := p.Exec(ctx, "CREATE TABLE t_amb (id int);")
	require.NoError(t, err)

	// Fail the bookkeeping half after the non-transactional SQL has committed.
	_, err = p.Exec(ctx, "ALTER TABLE migraine_revisions RENAME TO migraine_revisions_hidden;")
	require.NoError(t, err)

	//nolint:exhaustruct
	mig := &domains.Migration{Name: "0001_amb"}
	err = repo.ApplyMigrationFromFile(ctx, "v1.0.0", mig,
		"CREATE INDEX CONCURRENTLY idx_amb ON t_amb (id);",
		"DROP INDEX CONCURRENTLY IF EXISTS idx_amb;",
	)
	require.Error(t, err, "revision bookkeeping failure must surface")

	_, err = p.Exec(ctx, "ALTER TABLE migraine_revisions_hidden RENAME TO migraine_revisions;")
	require.NoError(t, err)

	require.True(t, indexExists(t, repo, "idx_amb"), "CONCURRENTLY index creation is not rolled back")
	require.Zero(t, activeRevisionCount(t, repo, "0001_amb"))

	ops, err := repo.ListRepairOperations(ctx)
	require.NoError(t, err)
	require.Len(t, ops, 1, "ambiguous non-transactional apply must leave a repair marker")
	require.Equal(t, migraine.RepairDirectionUp, ops[0].Direction)
	require.Equal(t, "v1.0.0", ops[0].Tag)
	require.Equal(t, "0001_amb", ops[0].Name)
	require.Equal(t, "DROP INDEX CONCURRENTLY IF EXISTS idx_amb;", ops[0].DownSQL)

	dir := finalizedDir(t, map[string]string{
		"0001_amb.up.sql": "CREATE INDEX CONCURRENTLY idx_amb ON t_amb (id);\n",
	})
	err = apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(dir),
		apply.WithOutput(io.Discard),
	).Execute(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "migraine repair list")
}

// Transactional migrations commit or roll back SQL and bookkeeping together,
// so a failure in either half must never create a repair marker.
func TestTransactionalFailureLeavesNoRepairMarker(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	//nolint:exhaustruct
	mig := &domains.Migration{Name: "0001_tx_sql"}
	err := repo.ApplyMigrationFromFile(ctx, "v1.0.0", mig,
		"CREATE TABLE tx_sql_rollback (id int); SELECT 1/0;", "")
	require.Error(t, err)
	require.False(t, tableExists(t, repo, "tx_sql_rollback"))

	_, err = p.Exec(ctx, "ALTER TABLE migraine_revisions RENAME TO migraine_revisions_hidden;")
	require.NoError(t, err)

	//nolint:exhaustruct
	migBookkeeping := &domains.Migration{Name: "0002_tx_bookkeeping"}
	err = repo.ApplyMigrationFromFile(ctx, "v1.0.0", migBookkeeping,
		"CREATE TABLE tx_bookkeeping_rollback (id int);", "")
	require.Error(t, err)

	_, err = p.Exec(ctx, "ALTER TABLE migraine_revisions_hidden RENAME TO migraine_revisions;")
	require.NoError(t, err)
	require.False(t, tableExists(t, repo, "tx_bookkeeping_rollback"))

	ops, err := repo.ListRepairOperations(ctx)
	require.NoError(t, err)
	require.Empty(t, ops, "transactional failures are atomic and need no repair marker")
}

func TestNonTransactionalRollbackLeavesRepairMarkerOnFailure(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	_, err := p.Exec(ctx, "CREATE TABLE t_rb (id int); CREATE INDEX idx_rb ON t_rb (id);")
	require.NoError(t, err)

	down := "DROP INDEX CONCURRENTLY IF EXISTS idx_rb;"
	record(t, repo, "v1.0.0", "0002_rb")

	_, err = p.Exec(ctx, "ALTER TABLE migraine_revisions RENAME TO migraine_revisions_hidden;")
	require.NoError(t, err)

	//nolint:exhaustruct
	mig := &domains.Migration{Name: "0002_rb"}
	err = repo.RollbackMigrationFromFile(ctx, "v1.0.0", mig, down)
	require.Error(t, err, "soft-delete failure must surface")

	_, err = p.Exec(ctx, "ALTER TABLE migraine_revisions_hidden RENAME TO migraine_revisions;")
	require.NoError(t, err)

	require.False(t, indexExists(t, repo, "idx_rb"), "DROP INDEX CONCURRENTLY already committed")
	require.Equal(t, 1, activeRevisionCount(t, repo, "0002_rb"), "revision stays active when soft-delete failed")

	ops, err := repo.ListRepairOperations(ctx)
	require.NoError(t, err)
	require.Len(t, ops, 1)
	require.Equal(t, migraine.RepairDirectionDown, ops[0].Direction)
	require.Equal(t, "v1.0.0", ops[0].Tag)
	require.Equal(t, "0002_rb", ops[0].Name)
	require.Equal(t, down, ops[0].DownSQL)

	dir := finalizedDir(t, map[string]string{
		"0001_done.up.sql": "CREATE TABLE 0001_done (id int);\n",
	})
	err = apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(dir),
		apply.WithOutput(io.Discard),
	).Execute(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "migraine repair list")
}

// If bookkeeping commits but the process dies before the marker is deleted,
// the marker must survive alongside the already-recorded revision state.
func TestRepairMarkerSurvivesCrashAfterBookkeeping(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	_, err := p.Exec(ctx, "CREATE TABLE t_crash (id int);")
	require.NoError(t, err)

	// Reject only the final DELETE so revision INSERT commits first, exactly
	// like a crash in the window between bookkeeping and marker removal.
	_, err = p.Exec(ctx, `
CREATE FUNCTION fail_repair_delete() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'injected crash before repair marker deletion';
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER fail_repair_delete BEFORE DELETE ON migraine_repair_operations
    FOR EACH ROW EXECUTE FUNCTION fail_repair_delete();`)
	require.NoError(t, err)

	upSQL := "CREATE INDEX CONCURRENTLY idx_crash ON t_crash (id);\n"
	//nolint:exhaustruct
	mig := &domains.Migration{
		Name: "0003_crash",
		Hash: &domains.MigrationHash{Up: utils.CalcH2([]byte(upSQL))},
	}
	err = repo.ApplyMigrationFromFile(ctx, "v1.0.0", mig,
		upSQL,
		"DROP INDEX CONCURRENTLY IF EXISTS idx_crash;",
	)
	require.Error(t, err)

	require.True(t, indexExists(t, repo, "idx_crash"))
	require.Equal(t, 1, activeRevisionCount(t, repo, "0003_crash"),
		"revision bookkeeping already committed before the crash")

	ops, err := repo.ListRepairOperations(ctx)
	require.NoError(t, err)
	require.Len(t, ops, 1, "marker must survive a crash after revision bookkeeping")
	require.Equal(t, utils.CalcH2([]byte(upSQL)), ops[0].Checksum)

	dir := finalizedDir(t, map[string]string{
		"0003_crash.up.sql": upSQL,
	})
	err = apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(dir),
		apply.WithOutput(io.Discard),
	).Execute(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "migraine repair list")

	_, err = p.Exec(ctx, "DROP TRIGGER fail_repair_delete ON migraine_repair_operations;")
	require.NoError(t, err)
	require.NoError(t, repo.FinishRepairOperation(ctx, ops[0].ID))

	ops, err = repo.ListRepairOperations(ctx)
	require.NoError(t, err)
	require.Empty(t, ops)

	require.NoError(t, apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(dir),
		apply.WithOutput(io.Discard),
	).Execute(ctx))
	require.Equal(t, 1, activeRevisionCount(t, repo, "0003_crash"), "no duplicate revision after repair")
}
