package apply_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/usecases/apply"
)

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

	t.Run("an unfilled hash is reported and the run continues", func(t *testing.T) {
		t.Parallel()

		dir, before := write(t,
			"revisions:\n  - name: 0001_orders\n",
			map[string]string{"0001_orders.up.sql": "CREATE TABLE orders (id int);\n"})

		var out bytes.Buffer

		err := apply.New(
			apply.WithMigrationDir(dir),
			apply.WithOutput(&out),
		).Execute(context.Background())

		require.NoError(t, err, "the pod cannot run fmt, so an unfilled hash must not block the deploy")
		require.Equal(t, before, changelogOf(t, dir), "apply must not fill the hash either")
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
