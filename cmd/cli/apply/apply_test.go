package apply //nolint:testpackage // tests the unexported resolveTagFromChangelog fallback directly

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/domains"
)

// TestResolveTagFromChangelogMatchesStrictSchema pins the --tag fallback to
// the same schema domains.Changelog.ReadFrom enforces: the fallback must
// return the version ReadFrom accepts, and must not quietly read a version
// out of a changelog the strict decoder refuses.
func TestResolveTagFromChangelogMatchesStrictSchema(t *testing.T) {
	t.Parallel()

	t.Run("valid changelog returns the version accepted by ReadFrom", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		body := `version: v1.2.3
revisions:
  - name: 0001_orders
    hash:
      up: h2:up-hash
`
		require.NoError(t, os.WriteFile(filepath.Join(dir, "changelog.yml"), []byte(body), 0o600))

		var strict domains.Changelog

		got, err := strict.ReadFrom(filepath.Join(dir, "changelog.yml"))
		require.NoError(t, err)
		require.Equal(t, "v1.2.3", got.Version)
		require.Equal(t, got.Version, resolveTagFromChangelog(dir, "changelog.yml"))
	})

	t.Run("legacy schema rejected by ReadFrom yields no tag", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		body := `version: v1.2.3
revisions:
  - id: 0001_orders
    h1: ""
`
		require.NoError(t, os.WriteFile(filepath.Join(dir, "changelog.yml"), []byte(body), 0o600))

		var strict domains.Changelog

		_, err := strict.ReadFrom(filepath.Join(dir, "changelog.yml"))
		require.Error(t, err)
		require.Empty(t, resolveTagFromChangelog(dir, "changelog.yml"))
	})

	t.Run("missing changelog yields no tag", func(t *testing.T) {
		t.Parallel()

		require.Empty(t, resolveTagFromChangelog(t.TempDir(), "changelog.yml"))
	})
}
