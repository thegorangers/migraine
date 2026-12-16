package domains_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/domains"
)

func writeChangelog(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "changelog.yml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))

	return path
}

func TestChangelog_ReadFrom_HappyPath(t *testing.T) {
	t.Parallel()

	path := writeChangelog(t, `revisions:
  - name: 0001_create_items
    hash:
      up: h1:up-hash
      down: h1:down-hash
`)

	var c domains.Changelog

	got, err := c.ReadFrom(path)
	require.NoError(t, err)
	require.Len(t, got.Revisions, 1)
	require.Equal(t, "0001_create_items", got.Revisions[0].Name)
	require.Equal(t, "h1:up-hash", got.Revisions[0].Hash.Up)
	require.Equal(t, "h1:down-hash", got.Revisions[0].Hash.Down)
}

// TestChangelog_ReadFrom_LegacySchema_RejectsEmptyName guards against the
// silent-corruption mode that bit a service on 2026-04-27: a changelog
// using the deprecated `id:` + `h1:` keys parsed without error and produced
// `Migration{Name: ""}` rows. The reconciler then collided every empty-name
// revision into a single map slot and re-added the real files alongside,
// inflating the migration plan and breaking apply on `.up.sql not found`.
func TestChangelog_ReadFrom_LegacySchema_RejectsEmptyName(t *testing.T) {
	t.Parallel()

	path := writeChangelog(t, `revisions:
  - id: 0001_create_items
    h1: ""
`)

	var c domains.Changelog

	_, err := c.ReadFrom(path)
	require.Error(t, err)
	require.Contains(t, err.Error(), "field id not found")
}

// TestChangelog_ReadFrom_EmptyName_Rejected asserts that even with the
// correct schema, a missing/empty `name:` is treated as malformed rather
// than silently absorbed.
func TestChangelog_ReadFrom_EmptyName_Rejected(t *testing.T) {
	t.Parallel()

	path := writeChangelog(t, `revisions:
  - name: ""
    hash:
      up: h1:foo
      down: h1:bar
`)

	var c domains.Changelog

	_, err := c.ReadFrom(path)
	require.Error(t, err)
	require.Contains(t, err.Error(), "empty name")
}

// TestChangelogReadsVersion checks that the release version carried at the
// top of changelog.yml is part of the strict schema, not an unknown field
// rejected by KnownFields(true).
func TestChangelogReadsVersion(t *testing.T) {
	t.Parallel()

	path := writeChangelog(t, `version: v1.2.3
revisions:
  - name: 0001_create_items
    hash:
      up: h2:up-hash
      down: h2:down-hash
`)

	var c domains.Changelog

	got, err := c.ReadFrom(path)
	require.NoError(t, err)
	require.Equal(t, "v1.2.3", got.Version)
	require.Len(t, got.Revisions, 1)
	require.Equal(t, "0001_create_items", got.Revisions[0].Name)

	// fmt reads and rewrites the same struct; the version must survive a
	// round-trip through WriteTo.
	out := filepath.Join(t.TempDir(), "rewritten.yml")
	require.NoError(t, got.WriteTo(out))

	var rewritten domains.Changelog

	again, err := rewritten.ReadFrom(out)
	require.NoError(t, err)
	require.Equal(t, "v1.2.3", again.Version)
}

func TestChangelog_ReadFrom_MissingFile_ReturnsEmpty(t *testing.T) {
	t.Parallel()

	var c domains.Changelog

	got, err := c.ReadFrom(filepath.Join(t.TempDir(), "no-such.yml"))
	require.NoError(t, err)
	require.Empty(t, got.Revisions)
}
