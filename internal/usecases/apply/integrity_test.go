package apply_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/apply"
	"github.com/thegorangers/migraine/internal/utils"
)

// recordingRepo is a unit-test MigraineRepo that records whether any
// migration mutation reached the database layer.
type recordingRepo struct {
	applied      []string
	rolledBack   []string
	execCalls    int
	createdTable int
	baselined    int
}

func (r *recordingRepo) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	r.execCalls++

	return pgconn.CommandTag{}, nil
}

func (r *recordingRepo) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil //nolint:nilnil // stub Query is unused by the apply paths under test
}

func (r *recordingRepo) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

func (r *recordingRepo) GetRevisions(context.Context) (*domains.Changelog, error) {
	return &domains.Changelog{}, nil
}

func (r *recordingRepo) GetRevisionsNewerThanTag(context.Context, string) ([]*domains.Migration, error) {
	return nil, nil
}

func (r *recordingRepo) GetDownSQL(context.Context, string, string) (string, error) {
	return "", nil
}

func (r *recordingRepo) ApplyMigrationFromFile(_ context.Context, _ string, m *domains.Migration, _, _ string) error {
	r.applied = append(r.applied, m.Name)

	return nil
}

func (r *recordingRepo) RollbackMigrationFromFile(_ context.Context, _ string, m *domains.Migration, _ string) error {
	r.rolledBack = append(r.rolledBack, m.Name)

	return nil
}

func (r *recordingRepo) BaselineUntaggedRevisions(context.Context, string) (int64, error) {
	r.baselined++

	return 0, nil
}

func (r *recordingRepo) ListActiveTags(context.Context) ([]string, error) {
	return nil, nil
}

func (r *recordingRepo) AcquireApplySessionLock(context.Context) (func(), error) {
	return func() {}, nil
}

func (r *recordingRepo) ListRepairOperations(context.Context) ([]migraine.RepairOperation, error) {
	return nil, nil
}

func (r *recordingRepo) CreateMigraineRevisionsTable(context.Context) error {
	r.createdTable++

	return nil
}

// TestApplyRejectsDuplicateChangelogName pins strict apply to rejecting a
// catalogue that lists the same revision name twice, even when only one
// .up.sql exists on disk. No confirmation, schema initialization or SQL may
// happen.
func TestApplyRejectsDuplicateChangelogName(t *testing.T) {
	t.Parallel()

	upSQL := "CREATE TABLE orders (id int);\n"
	dir, before := write(t,
		"revisions:\n"+
			"  - name: 0001_orders\n"+
			"    hash:\n"+
			"      up: "+utils.CalcH2([]byte(upSQL))+"\n"+
			"  - name: 0001_orders\n"+
			"    hash:\n"+
			"      up: "+utils.CalcH2([]byte(upSQL))+"\n",
		map[string]string{"0001_orders.up.sql": upSQL})

	repo := &recordingRepo{}
	confirmed := false

	var out bytes.Buffer

	err := apply.New(
		apply.WithMigrationDir(dir),
		apply.WithRepo(repo),
		apply.WithConfirmFunc(func(context.Context) bool {
			confirmed = true

			return true
		}),
		apply.WithOutput(&out),
	).Execute(context.Background())

	require.Error(t, err, "a duplicate name inside changelog.yml must fail strict apply")
	require.Equal(t, before, changelogOf(t, dir))
	require.False(t, confirmed, "duplicate catalogue entries must fail before the confirmation prompt")
	require.Empty(t, repo.applied)
	require.Empty(t, repo.rolledBack)
	require.Zero(t, repo.execCalls, "no SQL may run for a duplicate changelog name")
	require.Zero(t, repo.createdTable, "tracking schema must not be initialized")
	require.Zero(t, repo.baselined, "baseline must not run")
	require.Contains(t, out.String(), "0001_orders")
}

// write lays out a migration directory and returns its path together with the
// changelog's exact bytes, so a test can assert the file was left alone.
func write(t *testing.T, changelog string, files map[string]string) (string, string) {
	t.Helper()

	dir := t.TempDir()
	for name, body := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600))
	}

	require.NoError(t, os.WriteFile(filepath.Join(dir, "changelog.yml"), []byte(changelog), 0o600))

	return dir, changelog
}

func changelogOf(t *testing.T, dir string) string {
	t.Helper()

	b, err := os.ReadFile(filepath.Join(dir, "changelog.yml"))
	require.NoError(t, err)

	return string(b)
}

// TestApplyRejectsMissingHash pins production apply to a finalised catalogue:
// a revision without a recorded hash is an unfinished artefact that fmt was
// supposed to complete before the image/ConfigMap was built. Apply must stop,
// leave changelog.yml untouched and never reach the database with an apply.
func TestApplyRejectsMissingHash(t *testing.T) {
	t.Parallel()

	upSQL := "CREATE TABLE orders (id int);\n"
	newSQL := "CREATE TABLE items (id int);\n"
	dir, before := write(t,
		"version: v1.2.3\n"+
			"revisions:\n"+
			"  - name: 0001_orders\n"+
			"    hash:\n"+
			"      up: "+utils.CalcH2([]byte(upSQL))+"\n"+
			"  - name: 0002_items\n",
		map[string]string{
			"0001_orders.up.sql": upSQL,
			"0002_items.up.sql":  newSQL,
		})

	repo := &recordingRepo{}

	var out bytes.Buffer

	err := apply.New(
		apply.WithMigrationDir(dir),
		apply.WithRepo(repo),
		apply.WithTag("v1.2.3"),
		apply.WithOutput(&out),
	).Execute(context.Background())

	require.Error(t, err, "an unfilled hash must fail production apply")
	require.Equal(t, before, changelogOf(t, dir), "a rejected apply must not rewrite the catalogue")
	require.Empty(t, repo.applied, "no migration may reach the database when the catalogue has no hash")
	require.Empty(t, repo.rolledBack, "a forward apply with an unfinished catalogue must not roll back either")
	require.Contains(t, out.String(), "0002_items")
}

// TestApplyNeverWritesTheChangelog is the regression for the whole change:
// phase 1 used to reconcile the directory INTO changelog.yml, so an apply
// rewrote hashes from whatever was on disk. In a pod that write dies with the
// Job, but on a developer's machine it landed in the working tree — and it
// rewrote the very hash the check is supposed to verify.
func TestApplyNeverWritesTheChangelog(t *testing.T) {
	t.Parallel()

	t.Run("a hash that disagrees with the file stops the run", func(t *testing.T) {
		t.Parallel()

		dir, before := write(t,
			"revisions:\n"+
				"  - name: 0001_orders\n"+
				"    hash:\n"+
				"      up: h2:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n",
			map[string]string{"0001_orders.up.sql": "CREATE TABLE orders (id int);\n"})

		var out bytes.Buffer

		err := apply.New(
			apply.WithMigrationDir(dir),
			apply.WithOutput(&out),
		).Execute(context.Background())

		require.Error(t, err, "a file that is not the file the hash was taken from must not be applied")
		require.Equal(t, before, changelogOf(t, dir), "the hash must not be rewritten to match the file")
		require.Contains(t, out.String(), "0001_orders")
	})

	t.Run("an unfilled hash is reported and stops the run", func(t *testing.T) {
		t.Parallel()

		dir, before := write(t,
			"revisions:\n  - name: 0001_orders\n",
			map[string]string{"0001_orders.up.sql": "CREATE TABLE orders (id int);\n"})

		var out bytes.Buffer

		err := apply.New(
			apply.WithMigrationDir(dir),
			apply.WithOutput(&out),
		).Execute(context.Background())

		require.Error(t, err, "fmt must run before the production artifact is built")
		require.Equal(t, before, changelogOf(t, dir), "apply must not fill the hash either")
		require.Contains(t, out.String(), "0001_orders")
	})

	t.Run("a file with no changelog entry stops the run", func(t *testing.T) {
		t.Parallel()

		dir, before := write(t,
			"revisions:\n  - name: 0001_orders\n",
			map[string]string{
				"0001_orders.up.sql": "CREATE TABLE orders (id int);\n",
				"0002_items.up.sql":  "CREATE TABLE items (id int);\n",
			})

		var out bytes.Buffer

		err := apply.New(
			apply.WithMigrationDir(dir),
			apply.WithOutput(&out),
		).Execute(context.Background())

		require.Error(t, err, "the alternative to stopping is silently not applying 0002_items")
		require.Equal(t, before, changelogOf(t, dir), "apply must not add the entry — that is what fmt is for")
		require.Contains(t, out.String(), "0002_items")
	})
}
