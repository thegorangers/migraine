package integrity_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/integrity"
	"github.com/thegorangers/migraine/internal/utils"
)

type file struct {
	path, content string
}

func setup(t *testing.T, changelog string, files ...file) string {
	t.Helper()

	dir := t.TempDir()
	for _, f := range files {
		full := filepath.Join(dir, f.path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(f.content), 0o600))
	}

	if changelog != "" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "changelog.yml"), []byte(changelog), 0o600))
	}

	return dir
}

func kinds(rep *integrity.Report) []integrity.Kind {
	out := make([]integrity.Kind, 0, len(rep.Findings))
	for _, f := range rep.Findings {
		out = append(out, f.Kind)
	}

	return out
}

const upSQL = "CREATE TABLE t (id int);\n"

func TestInspect_Clean(t *testing.T) {
	t.Parallel()

	h := utils.CalcH2([]byte(upSQL))
	dir := setup(t,
		"revisions:\n  - name: 0001_a\n    hash:\n      up: "+h+"\n      down: \"\"\n",
		file{"0001_a.up.sql", upSQL},
	)

	rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
	require.NoError(t, err)
	require.Empty(t, kinds(rep), "a clean directory must produce no findings")
}

// The gate: file changed, hash not recomputed.
func TestInspect_HashMismatch(t *testing.T) {
	t.Parallel()

	stale := utils.CalcH2([]byte("SOMETHING ELSE;\n"))
	dir := setup(t,
		"revisions:\n  - name: 0001_a\n    hash:\n      up: "+stale+"\n      down: \"\"\n",
		file{"0001_a.up.sql", upSQL},
	)

	rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
	require.NoError(t, err)
	require.Contains(t, kinds(rep), integrity.KindHashMismatch)
}

// An h1 hash keeps verifying, and is reported as legacy rather than as drift.
func TestInspect_LegacyH1_VerifiesAndWarns(t *testing.T) {
	t.Parallel()

	h1 := utils.CalcH1([]byte(upSQL))
	dir := setup(t,
		"revisions:\n  - name: 0001_a\n    hash:\n      up: "+h1+"\n      down: \"\"\n",
		file{"0001_a.up.sql", upSQL},
	)

	rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
	require.NoError(t, err)
	require.NotContains(t, kinds(rep), integrity.KindHashMismatch,
		"h1 and h2 are representations of one file, not a mismatch")
	require.Contains(t, kinds(rep), integrity.KindLegacyHash)
}

func TestInspect_UnknownHash(t *testing.T) {
	t.Parallel()

	for _, cl := range []struct {
		name, body string
	}{
		{"empty string", "revisions:\n  - name: 0001_a\n    hash:\n      up: \"\"\n      down: \"\"\n"},
		{"field absent", "revisions:\n  - name: 0001_a\n"},
	} {
		t.Run(cl.name, func(t *testing.T) {
			t.Parallel()

			dir := setup(t, cl.body, file{"0001_a.up.sql", upSQL})

			rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
			require.NoError(t, err)
			require.Contains(t, kinds(rep), integrity.KindUnknownHash)
		})
	}
}

func TestInspect_OrphanFileAndMissingFile(t *testing.T) {
	t.Parallel()

	t.Run("file on disk without a changelog entry", func(t *testing.T) {
		t.Parallel()

		dir := setup(t, "revisions: []\n", file{"0001_a.up.sql", upSQL})

		rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
		require.NoError(t, err)
		require.Contains(t, kinds(rep), integrity.KindOrphanFile)
	})

	t.Run("entry without a file on disk", func(t *testing.T) {
		t.Parallel()

		dir := setup(t, "revisions:\n  - name: 0001_a\n")

		rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
		require.NoError(t, err)
		require.Contains(t, kinds(rep), integrity.KindMissingFile)
	})
}

// catalog restarts numbering inside each version directory, so two files can
// share a basename. Keying by basename alone would silently compare an entry
// against the wrong file.
func TestInspect_DuplicateNameAcrossVersionDirs(t *testing.T) {
	t.Parallel()

	dir := setup(t,
		"revisions:\n  - name: 0001_a\n",
		file{"v0.0.1/0001_a.up.sql", upSQL},
		file{"v0.0.2/0001_a.up.sql", "DROP TABLE t;\n"},
	)

	rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
	require.NoError(t, err)
	require.Contains(t, kinds(rep), integrity.KindDuplicateName)
}

// Two changelog entries claiming the same name are ambiguous even when only
// one .up.sql exists on disk: the reconciler would otherwise apply or diff
// against an arbitrary one of them.
func TestInspect_DuplicateChangelogName(t *testing.T) {
	t.Parallel()

	dir := setup(t,
		"revisions:\n  - name: 0001_a\n  - name: 0001_a\n",
		file{"0001_a.up.sql", upSQL},
	)

	rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
	require.NoError(t, err)
	require.Contains(t, kinds(rep), integrity.KindDuplicateName)
	require.Equal(t, []string{"0001_a"}, rep.Names(integrity.KindDuplicateName))
}

// A migration with no .down.sql is not a violation, and neither is an empty
// one: create writes .down.sql empty on purpose.
func TestInspect_DownSideIsOptional(t *testing.T) {
	t.Parallel()

	t.Run("no down file at all", func(t *testing.T) {
		t.Parallel()

		h := utils.CalcH2([]byte(upSQL))
		dir := setup(t,
			"revisions:\n  - name: 0001_a\n    hash:\n      up: "+h+"\n      down: \"\"\n",
			file{"0001_a.up.sql", upSQL},
		)

		rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
		require.NoError(t, err)
		require.Empty(t, kinds(rep))
	})

	t.Run("empty down file is hashed like any other", func(t *testing.T) {
		t.Parallel()

		h := utils.CalcH2([]byte(upSQL))
		hd := utils.CalcH2(nil)
		dir := setup(t,
			"revisions:\n  - name: 0001_a\n    hash:\n      up: "+h+"\n      down: "+hd+"\n",
			file{"0001_a.up.sql", upSQL},
			file{"0001_a.down.sql", ""},
		)

		rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
		require.NoError(t, err)
		require.Empty(t, kinds(rep))
	})

	t.Run("down file present but hash unknown is a finding", func(t *testing.T) {
		t.Parallel()

		h := utils.CalcH2([]byte(upSQL))
		dir := setup(t,
			"revisions:\n  - name: 0001_a\n    hash:\n      up: "+h+"\n      down: \"\"\n",
			file{"0001_a.up.sql", upSQL},
			file{"0001_a.down.sql", "DROP TABLE t;\n"},
		)

		rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
		require.NoError(t, err)
		require.Contains(t, kinds(rep), integrity.KindUnknownHash)
	})
}

// A missing changelog.yml is the product case: six files, no changelog.
func TestInspect_NoChangelogAtAll(t *testing.T) {
	t.Parallel()

	dir := setup(t, "", file{"0001_a.up.sql", upSQL})

	rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
	require.NoError(t, err)
	require.Contains(t, kinds(rep), integrity.KindOrphanFile)
}

// A path that is not there must not read as "empty, therefore clean": that is
// how a typo in a CI invocation passes as a green check.
func TestScan_MissingDirectoryIsAnError(t *testing.T) {
	t.Parallel()

	_, _, err := integrity.Scan(filepath.Join(t.TempDir(), "nope"))
	require.Error(t, err)
}

func TestInspect_MissingDirectoryIsAnError(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "nope")

	_, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
	require.Error(t, err)
}

// A down migration that cannot run in a transaction has to survive a replay:
// its statements and its bookkeeping cannot commit together, so a failure
// between them leaves the rollback half-done. Existence guards are what make
// running it again safe rather than fatal.
func TestInspect_NonTransactionalRollbackMustBeReplaySafe(t *testing.T) {
	t.Parallel()

	const up = "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx ON t (id);\n"

	t.Run("guarded rollback is accepted", func(t *testing.T) {
		t.Parallel()

		down := "DROP INDEX CONCURRENTLY IF EXISTS idx;\n"
		dir := setup(t,
			"revisions:\n  - name: 0003_idx\n    hash:\n      up: "+utils.CalcH2([]byte(up))+
				"\n      down: "+utils.CalcH2([]byte(down))+"\n",
			file{"0003_idx.up.sql", up},
			file{"0003_idx.down.sql", down},
		)

		rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
		require.NoError(t, err)
		require.Empty(t, kinds(rep))
	})

	t.Run("unguarded rollback is reported", func(t *testing.T) {
		t.Parallel()

		down := "DROP INDEX CONCURRENTLY idx;\n"
		dir := setup(t,
			"revisions:\n  - name: 0003_idx\n    hash:\n      up: "+utils.CalcH2([]byte(up))+
				"\n      down: "+utils.CalcH2([]byte(down))+"\n",
			file{"0003_idx.up.sql", up},
			file{"0003_idx.down.sql", down},
		)

		rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
		require.NoError(t, err)
		require.Contains(t, kinds(rep), integrity.KindUnsafeRollbackReplay)
	})

	t.Run("a transactional rollback needs no guard", func(t *testing.T) {
		t.Parallel()

		const txUp = "CREATE TABLE t (id int);\n"

		down := "DROP TABLE t;\n"
		dir := setup(t,
			"revisions:\n  - name: 0001_t\n    hash:\n      up: "+utils.CalcH2([]byte(txUp))+
				"\n      down: "+utils.CalcH2([]byte(down))+"\n",
			file{"0001_t.up.sql", txUp},
			file{"0001_t.down.sql", down},
		)

		rep, err := integrity.Inspect(dir, filepath.Join(dir, "changelog.yml"))
		require.NoError(t, err)
		require.Empty(t, kinds(rep),
			"a rollback that commits with its bookkeeping is never replayed")
	})
}
