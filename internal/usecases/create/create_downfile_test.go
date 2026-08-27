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

// The .down.sql is created empty, not seeded with a placeholder comment.
//
// A placeholder is indistinguishable from a real rollback to everything
// downstream: apply snapshots the file into the database, and a rollback then
// "succeeds" by executing a comment and deleting the revision row — the schema
// is untouched and the record is gone.
func TestCreate_DownFileIsEmpty(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	uc := create.New(
		create.WithMigrationDir(dir),
		create.WithMigrationName("add_orders"),
		create.WithLogger(slog.New(slog.DiscardHandler)),
	)
	require.NoError(t, uc.Execute(context.Background()))

	var upPath, downPath string

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)

	for _, e := range entries {
		switch {
		case strings.HasSuffix(e.Name(), ".up.sql"):
			upPath = filepath.Join(dir, e.Name())
		case strings.HasSuffix(e.Name(), ".down.sql"):
			downPath = filepath.Join(dir, e.Name())
		}
	}

	require.NotEmpty(t, upPath)
	require.NotEmpty(t, downPath)

	down, err := os.ReadFile(downPath)
	require.NoError(t, err)
	require.Empty(t, down, "down migration must start empty so an unwritten rollback cannot look written")

	up, err := os.ReadFile(upPath)
	require.NoError(t, err)
	require.NotEmpty(t, up, "up keeps its template: it is always written by hand")
}

// The changelog entry carries no hash field at all: the SQL does not exist
// yet, so there is nothing truthful to record.
func TestCreate_ChangelogEntryHasNoHashField(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	uc := create.New(
		create.WithMigrationDir(dir),
		create.WithMigrationName("add_orders"),
		create.WithLogger(slog.New(slog.DiscardHandler)),
	)
	require.NoError(t, uc.Execute(context.Background()))

	body, err := os.ReadFile(filepath.Join(dir, "changelog.yml"))
	require.NoError(t, err)
	require.NotContains(t, string(body), "hash:")
}
