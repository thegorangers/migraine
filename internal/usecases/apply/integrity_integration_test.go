//go:build integration

package apply_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/apply"
	"github.com/thegorangers/migraine/internal/utils"
)

// A duplicate name inside changelog.yml must stop a strict apply before any
// SQL runs, before tracking tables are created and before any revision row is
// written — even when only one .up.sql file exists on disk.
func TestApplyRejectsDuplicateChangelogNameBeforeSQLIntegration(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	repo := migraine.NewRepo(p)

	upSQL := "CREATE TABLE t_dup_name (id int);\n"
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "0001_dup_name.up.sql"), []byte(upSQL), 0o600))
	hash := utils.CalcH2([]byte(upSQL))
	changelog := "revisions:\n" +
		"  - name: 0001_dup_name\n    hash:\n      up: " + hash + "\n" +
		"  - name: 0001_dup_name\n    hash:\n      up: " + hash + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "changelog.yml"), []byte(changelog), 0o600))

	var out bytes.Buffer
	confirmed := false
	err := apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(dir),
		apply.WithConfirmFunc(func(context.Context) bool {
			confirmed = true

			return true
		}),
		apply.WithOutput(&out),
	).Execute(ctx)

	require.Error(t, err)
	require.False(t, confirmed)
	require.False(t, tableExists(t, repo, "t_dup_name"), "no migration SQL may execute")
	require.False(t, tableExists(t, repo, "migraine_revisions"), "no tracking schema or revision row may be written")
	require.False(t, tableExists(t, repo, "migraine_repair_operations"))
	assertChangelogUnchanged(t, dir, changelog)
}

func assertChangelogUnchanged(t *testing.T, dir, want string) {
	t.Helper()

	got, err := os.ReadFile(filepath.Join(dir, "changelog.yml"))
	require.NoError(t, err)
	require.Equal(t, want, string(got))
}
