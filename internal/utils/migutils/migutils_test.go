package migutils_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/repositories/goose"
	"github.com/thegorangers/migraine/internal/utils/migutils"
)

func TestGetGooseMigrationFilesMapMatchesZeroPaddedVersions(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for _, name := range []string{"00001_create_users.sql", "2_add_index.sql", "changelog.yml"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("-- +goose Up\n"), 0o600))
	}

	files, err := migutils.GetGooseMigrationFilesMap(dir)
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.Equal(t, filepath.Join(dir, "00001_create_users.sql"), files["1"])
	assert.Equal(t, filepath.Join(dir, "2_add_index.sql"), files["2"])
}

func TestGetGooseMigrationFilesMapRejectsDuplicateNormalizedVersion(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for _, name := range []string{"1_first.sql", "00001_second.sql"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("-- +goose Up\n"), 0o600))
	}

	_, err := migutils.GetGooseMigrationFilesMap(dir)
	require.Error(t, err, "two files normalizing to version 1 must fail instead of overwriting the map entry")
	assert.Contains(t, err.Error(), "1_first.sql")
	assert.Contains(t, err.Error(), "00001_second.sql")
}

func TestParseGooseMigrationFileKeepsNoTransactionAcrossStatements(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "00003_no_tx_func.sql")
	content := `-- +goose NO TRANSACTION
-- +goose Up
-- +goose StatementBegin
CREATE INDEX CONCURRENTLY idx_a ON a (id);
-- +goose StatementEnd

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS idx_a;
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	parsed, err := migutils.ParseGooseMigrationFile(&goose.ParseGooseMigrationFileParams{
		RevisionVersionID: "3",
		FileName:          path,
		Done:              false,
		MigDir:            dir,
	})
	require.NoError(t, err)
	assert.False(t, parsed[goose.GooseUP].IsTx)
	assert.Equal(t, "no_tx_func", parsed[goose.GooseUP].Name)
	assert.Contains(t, parsed[goose.GooseDOWN].Content, "DROP INDEX CONCURRENTLY IF EXISTS idx_a;")
}
