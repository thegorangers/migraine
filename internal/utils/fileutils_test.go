package utils_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/utils"
)

func TestFindFile(t *testing.T) {
	t.Parallel()

	t.Run("finds file in root directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "test.sql"), []byte("sql"), 0o600))

		path, err := utils.FindFile(dir, "test.sql")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, "test.sql"), path)
	})

	t.Run("finds file in nested directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		sub := filepath.Join(dir, "v1.0.0")
		require.NoError(t, os.MkdirAll(sub, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(sub, "migration.up.sql"), []byte("sql"), 0o600))

		path, err := utils.FindFile(dir, "migration.up.sql")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(sub, "migration.up.sql"), path)
	})

	t.Run("returns error when file not found", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()

		_, err := utils.FindFile(dir, "nonexistent.sql")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("returns error for invalid root", func(t *testing.T) {
		t.Parallel()

		_, err := utils.FindFile("/nonexistent/path/that/does/not/exist", "file.sql")
		assert.Error(t, err)
	})
}
