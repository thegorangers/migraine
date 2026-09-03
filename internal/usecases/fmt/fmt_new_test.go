package fmt_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	fmtuc "github.com/thegorangers/migraine/internal/usecases/fmt"
	"github.com/thegorangers/migraine/internal/utils"
)

const sqlA = "CREATE TABLE a (id int);\n"

func write(t *testing.T, dir, rel, content string) {
	t.Helper()

	full := filepath.Join(dir, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
}

func readChangelog(t *testing.T, dir string) string {
	t.Helper()

	b, err := os.ReadFile(filepath.Join(dir, "changelog.yml"))
	require.NoError(t, err)

	return string(b)
}

func run(t *testing.T, dir string, opts ...fmtuc.Option) fmtuc.Result {
	t.Helper()

	res, err := fmtuc.Format(context.Background(), dir, nil, opts...)
	require.NoError(t, err, "fmt must never fail on a well-formed directory")

	return res
}

// fmt is an instrument, not a gate. It never refuses.
func TestFormat_NeverFailsOnDivergedHash(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "0001_a.up.sql", sqlA)
	write(t, dir, "changelog.yml",
		"revisions:\n  - name: 0001_a\n    hash:\n      up: "+utils.CalcH2([]byte("OLD;\n"))+"\n      down: \"\"\n")

	res := run(t, dir)

	require.Len(t, res.Recomputed, 1)
	require.Equal(t, "0001_a", res.Recomputed[0].Name)
	require.Contains(t, readChangelog(t, dir), utils.CalcH2([]byte(sqlA)))
}

// Filling an unknown hash and recomputing a finalised one are opposite
// events and must not be reported as one list.
func TestFormat_SeparatesFilledFromRecomputed(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "0001_known.up.sql", sqlA)
	write(t, dir, "0002_unknown.up.sql", sqlA)
	write(t, dir, "changelog.yml",
		"revisions:\n"+
			"  - name: 0001_known\n    hash:\n      up: "+utils.CalcH2([]byte("OLD;\n"))+"\n      down: \"\"\n"+
			"  - name: 0002_unknown\n")

	res := run(t, dir)

	require.Equal(t, []string{"0002_unknown"}, res.Filled)
	require.Len(t, res.Recomputed, 1)
	require.Equal(t, "0001_known", res.Recomputed[0].Name)
}

// A lost merge hunk or a copied file leaves an .up.sql with no entry. The
// error message tells people to run fmt, so fmt has to actually fix it.
func TestFormat_AddsMissingEntries(t *testing.T) {
	t.Parallel()

	t.Run("orphan file next to an existing changelog", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		write(t, dir, "0001_a.up.sql", sqlA)
		write(t, dir, "changelog.yml", "revisions: []\n")

		res := run(t, dir)

		require.Equal(t, []string{"0001_a"}, res.Added)
		require.Contains(t, readChangelog(t, dir), "0001_a")
		require.Contains(t, readChangelog(t, dir), utils.CalcH2([]byte(sqlA)))
	})

	t.Run("no changelog at all", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		write(t, dir, "0001_a.up.sql", sqlA)

		res := run(t, dir)

		require.Equal(t, []string{"0001_a"}, res.Added)
		require.Contains(t, readChangelog(t, dir), "0001_a")
	})
}

// h1 and h2 of one file are two representations, not drift. Without this the
// first fmt after h2 lands would rewrite every hash in the fleet.
func TestFormat_LeavesLegacyH1Alone(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "0001_a.up.sql", sqlA)
	h1 := utils.CalcH1([]byte(sqlA))
	write(t, dir, "changelog.yml",
		"revisions:\n  - name: 0001_a\n    hash:\n      up: "+h1+"\n      down: \"\"\n")

	res := run(t, dir)

	require.Empty(t, res.Recomputed, "an h1 hash that still verifies is not diverged")
	require.Empty(t, res.Filled)
	require.Contains(t, readChangelog(t, dir), h1, "h1 must survive until --rehash")
}

func TestFormat_RehashConvertsH1ToH2(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "0001_a.up.sql", sqlA)
	write(t, dir, "changelog.yml",
		"revisions:\n  - name: 0001_a\n    hash:\n      up: "+utils.CalcH1([]byte(sqlA))+"\n      down: \"\"\n")

	res := run(t, dir, fmtuc.WithRehash(true))

	require.Equal(t, []string{"0001_a"}, res.Rehashed)
	require.Empty(t, res.Recomputed, "rehashing is not a recomputation of content")
	require.Contains(t, readChangelog(t, dir), utils.CalcH2([]byte(sqlA)))
}

func TestFormat_CheckDoesNotWrite(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "0001_a.up.sql", sqlA)

	before := "revisions:\n  - name: 0001_a\n"
	write(t, dir, "changelog.yml", before)

	res := run(t, dir, fmtuc.WithCheckOnly(true))

	require.Equal(t, []string{"0001_a"}, res.Filled)
	require.Equal(t, before, readChangelog(t, dir), "--check must not touch the file")
}

func TestFormat_MissingFileIsReportedNotSilenced(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "changelog.yml", "revisions:\n  - name: 0001_gone\n")

	res := run(t, dir)

	require.Equal(t, []string{"0001_gone"}, res.Missing)
}

func TestFormat_IsIdempotent(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "0001_a.up.sql", sqlA)
	write(t, dir, "0001_a.down.sql", "DROP TABLE a;\n")
	write(t, dir, "changelog.yml", "revisions:\n  - name: 0001_a\n")

	first := run(t, dir)
	require.Equal(t, []string{"0001_a"}, first.Filled)

	second := run(t, dir)
	require.Empty(t, second.Filled)
	require.Empty(t, second.Recomputed)
	require.Empty(t, second.Added)
}

// Two files claiming one name make every later check ambiguous, so fmt stops.
// The message must name every collision and read the same on every run —
// picking one out of a map would report a different file each time.
func TestFormat_DuplicateNamesAreReportedInFull(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "v0.0.1/0001_a.up.sql", sqlA)
	write(t, dir, "v0.0.2/0001_a.up.sql", "DROP TABLE a;\n")
	write(t, dir, "v0.0.1/0002_b.up.sql", sqlA)
	write(t, dir, "v0.0.2/0002_b.up.sql", "DROP TABLE b;\n")
	write(t, dir, "changelog.yml", "revisions: []\n")

	_, err := fmtuc.Format(context.Background(), dir, nil)
	require.Error(t, err)

	first := err.Error()
	require.Contains(t, first, "0001_a")
	require.Contains(t, first, "0002_b", "every collision must be named, not just one")

	for range 5 {
		_, again := fmtuc.Format(context.Background(), dir, nil)
		require.Equal(t, first, again.Error(), "the message must not depend on map order")
	}
}

// Catalogues keep migrations under a directory per release, so the ordinary
// path — filling a hash for a migration that is not at the top level — has to
// be exercised at that layout and not only at a flat one.
func TestFormat_FillsHashesForMigrationsInVersionDirectories(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, dir, "v0.0.1/0001_create.up.sql", sqlA)
	write(t, dir, "v0.0.1/0001_create.down.sql", "DROP TABLE a;\n")
	write(t, dir, "changelog.yml", "revisions:\n  - name: 0001_create\n")

	res := run(t, dir)

	require.Equal(t, []string{"0001_create"}, res.Filled)

	body := readChangelog(t, dir)
	require.Contains(t, body, utils.CalcH2([]byte(sqlA)))
	require.Contains(t, body, utils.CalcH2([]byte("DROP TABLE a;\n")),
		"the down side is hashed too, from its own file in the version directory")
}
