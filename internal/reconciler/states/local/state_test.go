package local_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/reconciler/states/local"
	"github.com/thegorangers/migraine/internal/utils"
)

func TestStateProvider_RecursiveScan(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Create nested directory structure
	usersDir := filepath.Join(dir, "users")
	require.NoError(t, os.MkdirAll(usersDir, 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(usersDir, "20260220120000_create_users.up.sql"),
		[]byte("CREATE TABLE users (id int);"), 0o600,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(usersDir, "20260220120000_create_users.down.sql"),
		[]byte("DROP TABLE users;"), 0o600,
	))

	ordersDir := filepath.Join(dir, "orders")
	require.NoError(t, os.MkdirAll(ordersDir, 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(ordersDir, "20260221150000_add_orders.up.sql"),
		[]byte("CREATE TABLE orders (id int);"), 0o600,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(ordersDir, "20260221150000_add_orders.down.sql"),
		[]byte("DROP TABLE orders;"), 0o600,
	))

	sp := local.NewStateProvider(local.WithMigrationDir(dir))
	changelog, err := sp.GetState(t.Context())

	require.NoError(t, err)
	require.Len(t, changelog.Revisions, 2)
	// Should be sorted by name (timestamp prefix), not by directory name
	assert.Equal(t, "20260220120000_create_users", changelog.Revisions[0].Name)
	assert.Equal(t, "20260221150000_add_orders", changelog.Revisions[1].Name)
}

func TestStateProvider_RecursiveScan_SortOrder(t *testing.T) {
	t.Parallel()

	// Verify that files from a "z_" directory come BEFORE files from "a_" directory
	// when the migration timestamp is earlier
	dir := t.TempDir()

	// "z_feature" directory but earliest timestamp
	zDir := filepath.Join(dir, "z_feature")
	require.NoError(t, os.MkdirAll(zDir, 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(zDir, "20260101000000_first.up.sql"),
		[]byte("SELECT 1;"), 0o600,
	))

	// "a_feature" directory but latest timestamp
	aDir := filepath.Join(dir, "a_feature")
	require.NoError(t, os.MkdirAll(aDir, 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(aDir, "20260301000000_third.up.sql"),
		[]byte("SELECT 3;"), 0o600,
	))

	// Root directory, middle timestamp
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "20260201000000_second.up.sql"),
		[]byte("SELECT 2;"), 0o600,
	))

	sp := local.NewStateProvider(local.WithMigrationDir(dir))
	changelog, err := sp.GetState(t.Context())

	require.NoError(t, err)
	require.Len(t, changelog.Revisions, 3)
	assert.Equal(t, "20260101000000_first", changelog.Revisions[0].Name)
	assert.Equal(t, "20260201000000_second", changelog.Revisions[1].Name)
	assert.Equal(t, "20260301000000_third", changelog.Revisions[2].Name)
}

func TestStateProvider_EmptyDir(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	sp := local.NewStateProvider(local.WithMigrationDir(dir))
	changelog, err := sp.GetState(t.Context())

	require.NoError(t, err)
	assert.Empty(t, changelog.Revisions)
}

func TestStateProvider_IgnoresNonMigrationFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Create various non-migration files
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("# readme"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "migration.down.sql"), []byte("DROP TABLE;"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "changelog.yml"), []byte("revisions:"), 0o600))

	// One real migration
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "20260101000000_real.up.sql"),
		[]byte("SELECT 1;"), 0o600,
	))

	sp := local.NewStateProvider(local.WithMigrationDir(dir))
	changelog, err := sp.GetState(t.Context())

	require.NoError(t, err)
	require.Len(t, changelog.Revisions, 1)
	assert.Equal(t, "20260101000000_real", changelog.Revisions[0].Name)
}

func TestGetStateUsesH2ForUpAndDown(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	upPath := filepath.Join(dir, "0001_add_users.up.sql")
	downPath := filepath.Join(dir, "0001_add_users.down.sql")

	// Whitespace inside literals and multi-byte UTF-8 distinguish h2 (raw bytes)
	// from the legacy whitespace-stripping, byte-wise h1 hash.
	upSQL := "-- комментарий\nCREATE TABLE users (id int, role text DEFAULT 'read only');\n"
	downSQL := "-- откат\nDROP TABLE users; -- 'read only'  \n"

	require.NoError(t, os.WriteFile(upPath, []byte(upSQL), 0o600))
	require.NoError(t, os.WriteFile(downPath, []byte(downSQL), 0o600))

	sp := local.NewStateProvider(local.WithMigrationDir(dir))
	changelog, err := sp.GetState(t.Context())

	require.NoError(t, err)
	require.Len(t, changelog.Revisions, 1)

	expectedUp, err := utils.CalcH2ByPath(upPath)
	require.NoError(t, err)
	expectedDown, err := utils.CalcH2ByPath(downPath)
	require.NoError(t, err)

	got := changelog.Revisions[0]
	require.NotNil(t, got.Hash)
	assert.True(t, strings.HasPrefix(got.Hash.Up, utils.H2Prefix), "expected h2 up hash, got %q", got.Hash.Up)
	assert.True(t, strings.HasPrefix(got.Hash.Down, utils.H2Prefix), "expected h2 down hash, got %q", got.Hash.Down)
	assert.Equal(t, expectedUp, got.Hash.Up)
	assert.Equal(t, expectedDown, got.Hash.Down)
}
