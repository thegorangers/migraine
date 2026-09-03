package create_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/usecases/create"
)

func migrationsWith(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	for rel, content := range files {
		full := filepath.Join(dir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}

	return dir
}

func createIn(t *testing.T, dir string, opts ...create.Option) {
	t.Helper()

	all := append([]create.Option{
		create.WithMigrationDir(dir),
		create.WithMigrationName("add_orders"),
		create.WithLogger(slog.New(slog.DiscardHandler)),
	}, opts...)

	require.NoError(t, create.New(all...).Execute(context.Background()))
}

// upFiles returns every .up.sql under dir, as paths relative to it.
func upFiles(t *testing.T, dir string) []string {
	t.Helper()

	var out []string

	require.NoError(t, filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && strings.HasSuffix(path, ".up.sql") {
			rel, rErr := filepath.Rel(dir, path)
			if rErr != nil {
				return rErr
			}

			out = append(out, rel)
		}

		return nil
	}))

	return out
}

func created(t *testing.T, dir string, before []string) string {
	t.Helper()

	had := map[string]bool{}
	for _, f := range before {
		had[f] = true
	}

	for _, f := range upFiles(t, dir) {
		if !had[f] {
			return f
		}
	}

	t.Fatal("no migration was created")

	return ""
}

// Catalogues keep migrations under a directory per release, named by
// migrations/VERSION. Putting a new one at the top level instead is the state
// lint calls an orphan, and it is what the tools being replaced already do.
func TestCreate_PlacesTheMigrationInTheVersionDirectory(t *testing.T) {
	t.Parallel()

	dir := migrationsWith(t, map[string]string{
		"VERSION":                 "v0.1.0\n",
		"v0.1.0/0001_init.up.sql": "CREATE TABLE a (id int);\n",
		"changelog.yml":           "revisions:\n  - name: 0001_init\n",
	})

	before := upFiles(t, dir)
	createIn(t, dir)

	require.Equal(t, filepath.Join("v0.1.0", "0002_add_orders.up.sql"), created(t, dir, before))
}

// VERSION is written by hand and by scripts; three services in the fleet keep
// it without a trailing newline.
func TestCreate_TolerantOfHowVersionIsWritten(t *testing.T) {
	t.Parallel()

	for name, version := range map[string]string{
		"no trailing newline": "v0.0.1",
		"trailing spaces":     "  v0.0.1  \n",
		"crlf":                "v0.0.1\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := migrationsWith(t, map[string]string{"VERSION": version})

			createIn(t, dir)

			require.Equal(t, filepath.Join("v0.0.1", "0001_add_orders.up.sql"),
				created(t, dir, nil))
		})
	}
}

// The counter continues across version directories. Catalog restarts
// numbering in each one, and continuing that practice eventually produces two
// files with one basename, which lint treats as an error.
func TestCreate_CounterContinuesAcrossVersionDirectories(t *testing.T) {
	t.Parallel()

	dir := migrationsWith(t, map[string]string{
		"VERSION":              "v0.0.2\n",
		"v0.0.1/0009_a.up.sql": "SELECT 1;\n",
		"v0.0.1/0010_b.up.sql": "SELECT 1;\n",
		"v0.0.2/0011_c.up.sql": "SELECT 1;\n",
	})

	before := upFiles(t, dir)
	createIn(t, dir)

	require.Equal(t, filepath.Join("v0.0.2", "0012_add_orders.up.sql"), created(t, dir, before))
}

// A timestamp is not a counter. Oms carries one beside its four-digit names,
// and taking the maximum over everything would answer 20260816230420 — moving
// the service permanently onto the scheme this convention exists to leave.
func TestCreate_IgnoresTimestampPrefixesWhenCounting(t *testing.T) {
	t.Parallel()

	dir := migrationsWith(t, map[string]string{
		"VERSION":                            "v0.1.0\n",
		"v0.1.0/0010_b.up.sql":               "SELECT 1;\n",
		"v0.1.0/20260816230419_stage.up.sql": "SELECT 1;\n",
	})

	before := upFiles(t, dir)
	createIn(t, dir)

	require.Equal(t, filepath.Join("v0.1.0", "0011_add_orders.up.sql"), created(t, dir, before))
}

// The counter is the maximum, not the count: wallet skips 0003, and counting
// files would collide with a name already there.
func TestCreate_CountsFromTheMaximumNotTheTotal(t *testing.T) {
	t.Parallel()

	dir := migrationsWith(t, map[string]string{
		"VERSION":              "v0.0.1\n",
		"v0.0.1/0001_a.up.sql": "SELECT 1;\n",
		"v0.0.1/0002_b.up.sql": "SELECT 1;\n",
		"v0.0.1/0004_d.up.sql": "SELECT 1;\n",
	})

	before := upFiles(t, dir)
	createIn(t, dir)

	require.Equal(t, filepath.Join("v0.0.1", "0005_add_orders.up.sql"), created(t, dir, before))
}

// place and geocoder name migrations without any prefix at all.
func TestCreate_StartsAtOneWhereNothingIsNumbered(t *testing.T) {
	t.Parallel()

	dir := migrationsWith(t, map[string]string{
		"VERSION":                 "v0.0.9\n",
		"v0.0.9/add_phone.up.sql": "SELECT 1;\n",
	})

	before := upFiles(t, dir)
	createIn(t, dir)

	require.Equal(t, filepath.Join("v0.0.9", "0001_add_orders.up.sql"), created(t, dir, before))
}

// Six-digit counters are counters too: product uses them.
func TestCreate_SixDigitCountersAreCounters(t *testing.T) {
	t.Parallel()

	dir := migrationsWith(t, map[string]string{"000006_x.up.sql": "SELECT 1;\n"})

	before := upFiles(t, dir)
	createIn(t, dir)

	require.Equal(t, "000007_add_orders.up.sql", created(t, dir, before),
		"apply orders migrations by name, so a narrower counter beside a wider "+
			"one would run 0007 before 000010")
}

// Without a VERSION file nothing changes: files land where they always did.
func TestCreate_WithoutVersionFileUsesTheRoot(t *testing.T) {
	t.Parallel()

	dir := migrationsWith(t, map[string]string{"0003_a.up.sql": "SELECT 1;\n"})

	before := upFiles(t, dir)
	createIn(t, dir)

	require.Equal(t, "0004_add_orders.up.sql", created(t, dir, before))
}

// --folder stays the manual override it always was.
func TestCreate_FolderOverridesVersion(t *testing.T) {
	t.Parallel()

	dir := migrationsWith(t, map[string]string{"VERSION": "v0.1.0\n"})

	createIn(t, dir, create.WithFolder("hotfix"))

	require.Equal(t, filepath.Join("hotfix", "0001_add_orders.up.sql"), created(t, dir, nil))
}

// The first migration in a repository is created before the directory holding
// it exists — that is what `migration_create` does in a service that has never
// had one. Scanning a directory that is not there is a broken invocation
// everywhere else, but here it is the normal first call.
func TestCreate_WorksBeforeTheMigrationDirectoryExists(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "migrations")

	createIn(t, dir)

	require.Equal(t, "0001_add_orders.up.sql", created(t, dir, nil))
}
