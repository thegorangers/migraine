//go:build integration

package apply_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/apply"
	fmtuc "github.com/thegorangers/migraine/internal/usecases/fmt"
)

func pool(t *testing.T) *pgxpool.Pool {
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

	p, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(p.Close)

	return p
}

func dirWith(t *testing.T, names ...string) string {
	t.Helper()

	dir := t.TempDir()

	var entries strings.Builder

	entries.WriteString("revisions:\n")

	for _, n := range names {
		require.NoError(t, os.WriteFile(
			filepath.Join(dir, n+".up.sql"), []byte("CREATE TABLE "+n+" (id int);\n"), 0o600))
		entries.WriteString("  - name: " + n + "\n")
	}

	require.NoError(t, os.WriteFile(filepath.Join(dir, "changelog.yml"), []byte(entries.String()), 0o600))

	// Forward apply requires finalized hashes; fmt fills them the same way a
	// developer finalises the catalogue before building a release.
	_, err := fmtuc.Format(context.Background(), dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)

	return dir
}

func record(t *testing.T, repo *migraine.Repo, tag, name string) {
	t.Helper()

	down := "DROP TABLE " + name + ";"
	require.NoError(t, repo.InsertRevision(context.Background(), &revisions.InsertRevisionParams{
		Tag: tag, Name: name, Checksum: "h2:" + name, DownSql: &down,
	}))
}

// Rolling back to a tag that was never applied to this database is a mistake,
// not a request to move forward. Today the anchor query returns NULL for an
// unknown tag, the rollback set comes back empty, and apply quietly reports
// success having done the opposite of what was asked.
func TestApply_RollbackToUnknownTag_Refuses(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	_, err := p.Exec(ctx, "CREATE TABLE t0001 (id int); CREATE TABLE t0002 (id int);")
	require.NoError(t, err)

	record(t, repo, "v1.0.0", "t0001")
	record(t, repo, "v2.0.0", "t0002")

	// The catalogue is the old release's: it does not know t0002. That, and
	// not the tag being unheard of, is what makes this look like a rollback
	// aimed at a version this database never had.
	uc := apply.New(
		apply.WithMigrationDir(dirWith(t, "t0001")),
		apply.WithRepo(repo),
		apply.WithTag("v9.9.9"),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
	)

	err = uc.Execute(ctx)

	require.Error(t, err, "an unknown tag must not silently become a forward apply")
	require.Contains(t, err.Error(), "v9.9.9")
	require.Contains(t, err.Error(), "v1.0.0", "the error should name the tags that do exist")

	// A refusal that already changed something is not a refusal.
	var exists bool
	require.NoError(t, p.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 't0002')",
	).Scan(&exists))
	require.True(t, exists, "nothing may be rolled back before the refusal")
}

// Baseline stamps untagged rows with the target tag. Run before the mode is
// known, it moves the anchor past the very rows that were newer than the tag,
// so the rollback set comes back empty and nothing is rolled back.
func TestApply_RollbackWithUntaggedRowsNewerThanTag(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	_, err := p.Exec(ctx, "CREATE TABLE t0001 (id int); CREATE TABLE t0002 (id int);")
	require.NoError(t, err)

	record(t, repo, "v1.0.0", "t0001")
	record(t, repo, "", "t0002") // applied by a run without --tag

	// The rollback image carries only the migrations of v1.0.0.
	uc := apply.New(
		apply.WithMigrationDir(dirWith(t, "t0001")),
		apply.WithRepo(repo),
		apply.WithTag("v1.0.0"),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
	)

	require.NoError(t, uc.Execute(ctx))

	var exists bool
	require.NoError(t, p.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 't0002')",
	).Scan(&exists))

	require.False(t, exists, "the untagged migration newer than the tag must be rolled back")
}

// The migration directory and the target tag can come from independent
// sources: in the operator's configMap mode the tarball is placed by CI while
// the tag is read from a different ConfigMap. A catalogue built from a newer
// release than the tag describes contradicts itself, and no behaviour —
// applying, skipping, resurrecting — is what anyone asked for.
func TestApply_CatalogNewerThanTargetTag_Refuses(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	_, err := p.Exec(ctx, "CREATE TABLE t0001 (id int); CREATE TABLE t0002 (id int);")
	require.NoError(t, err)

	record(t, repo, "v1.0.0", "t0001")
	record(t, repo, "v2.0.0", "t0002") // newer than the target tag

	// The catalogue is from HEAD: it knows a migration neither release applied.
	uc := apply.New(
		apply.WithMigrationDir(dirWith(t, "t0001", "t0002", "t0003")),
		apply.WithRepo(repo),
		apply.WithTag("v1.0.0"),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
	)

	err = uc.Execute(ctx)

	require.Error(t, err)
	require.Contains(t, err.Error(), "t0003", "the error should name what the catalogue has and the database does not")
	require.Contains(t, err.Error(), "v1.0.0")

	var exists bool
	require.NoError(t, p.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 't0002')",
	).Scan(&exists))
	require.True(t, exists, "a refusal must change nothing")
}

// A pruned catalogue covers some of a rollback and not the rest. Serving half
// from reviewed files and half from copies frozen at apply time, without
// saying so, is the same "half done" this command refuses elsewhere.
func TestApply_RollbackRefusesPartiallyCoveredArchive(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	_, err := p.Exec(ctx, "CREATE TABLE t0001 (id int); CREATE TABLE t0002 (id int);")
	require.NoError(t, err)

	record(t, repo, "v1.0.0", "t0001")
	record(t, repo, "v2.0.0", "t0002")
	record(t, repo, "v2.0.0", "t0003")

	// The archive holds a down migration for one of the two being rolled back.
	history := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(history, "v2.0.0"), 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(history, "v2.0.0", "t0002.down.sql"), []byte("DROP TABLE t0002;\n"), 0o600))

	uc := apply.New(
		apply.WithMigrationDir(dirWith(t, "t0001")),
		apply.WithRepo(repo),
		apply.WithTag("v1.0.0"),
		apply.WithHistoryDir(history),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
	)

	err = uc.Execute(ctx)

	require.Error(t, err)
	require.Contains(t, err.Error(), "t0003", "the error must name what the archive does not cover")

	var exists bool
	require.NoError(t, p.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 't0002')",
	).Scan(&exists))
	require.True(t, exists, "a refusal must execute nothing")
}

// Every new release carries a tag this database has never seen — that is what
// a release is. Refusing on "unknown tag" alone would block all of them, which
// is how a deploy of v0.0.2 first failed in the cluster.
func TestApply_ForwardApplyUnderABrandNewTag(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	record(t, repo, "v0.0.1", "t0001")

	_, err := p.Exec(ctx, "CREATE TABLE t0001 (id int);")
	require.NoError(t, err)

	uc := apply.New(
		apply.WithMigrationDir(dirWith(t, "t0001", "t0002")),
		apply.WithRepo(repo),
		apply.WithTag("v0.0.2"),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
	)

	require.NoError(t, uc.Execute(ctx), "a new tag with pending migrations is an ordinary release")

	var exists bool
	require.NoError(t, p.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 't0002')",
	).Scan(&exists))
	require.True(t, exists, "the pending migration should have been applied")
}

// A rollback runs with the catalogue of the version being rolled back TO, so
// its files legitimately belong to a different release than the database — and
// its SQL comes from the archive or from the copies recorded at apply time, not
// from the files at all. Checking the directory there would refuse the one
// command an incident needs.
func TestApply_RollbackDoesNotCheckTheCatalogue(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	_, err := p.Exec(ctx, "CREATE TABLE t0001 (id int); CREATE TABLE t0002 (id int);")
	require.NoError(t, err)

	record(t, repo, "v1.0.0", "t0001")
	record(t, repo, "v2.0.0", "t0002")

	// A catalogue that forward mode would refuse outright: the recorded hash
	// does not belong to the file next to it.
	dir := dirWith(t, "t0001")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "changelog.yml"), []byte(
		"revisions:\n"+
			"  - name: t0001\n"+
			"    hash:\n"+
			"      up: h2:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n"), 0o600))

	uc := apply.New(
		apply.WithMigrationDir(dir),
		apply.WithRepo(repo),
		apply.WithTag("v1.0.0"),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
	)

	require.NoError(t, uc.Execute(ctx), "a rollback must not be gated on the catalogue it carries")

	var exists bool
	require.NoError(t, p.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 't0002')",
	).Scan(&exists))
	require.False(t, exists, "t0002 should have been rolled back")
}

// A rollback carries the catalogue of the release being rolled back to. An
// older catalogue with a missing hash must still execute DOWN and must never
// be routed through forward integrity (which rejects missing hashes).
func TestApply_RollbackWithMissingHashInOldCatalog(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)
	require.NoError(t, repo.CreateMigraineRevisionsTable(ctx))

	_, err := p.Exec(ctx, "CREATE TABLE t0001 (id int); CREATE TABLE t0002 (id int);")
	require.NoError(t, err)

	record(t, repo, "v1.0.0", "t0001")
	record(t, repo, "v2.0.0", "t0002")

	// The old catalogue has no hash on t0001 at all: forward apply rejects it
	// under ApplyPolicy, but a rollback must run DOWN from the DB snapshot.
	dir := dirWith(t, "t0001")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "changelog.yml"), []byte(
		"revisions:\n  - name: t0001\n"), 0o600))

	require.NoError(t, apply.New(
		apply.WithMigrationDir(dir),
		apply.WithRepo(repo),
		apply.WithTag("v1.0.0"),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
		apply.WithLogger(discardApplyLogger()),
		apply.WithOutput(io.Discard),
	).Execute(ctx))

	var t1Exists, t2Exists bool
	require.NoError(t, p.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 't0001')").Scan(&t1Exists))
	require.NoError(t, p.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 't0002')").Scan(&t2Exists))
	require.True(t, t1Exists, "rollback target revision must remain applied")
	require.False(t, t2Exists, "DOWN must execute even though the old catalogue has a missing hash")
	require.Zero(t, activeRevisionCount(t, repo, "t0002"))

	// Sanity check that the very same catalogue fails forward integrity.
	var out strings.Builder
	err = apply.New(
		apply.WithMigrationDir(dir),
		apply.WithRepo(repo),
		apply.WithOutput(&out),
	).Execute(ctx)
	require.ErrorContains(t, err, "integrity check failed")
	require.Contains(t, out.String(), "t0001")
}
