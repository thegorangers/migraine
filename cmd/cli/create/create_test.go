package create_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/cmd/cli/create"
	"github.com/thegorangers/migraine/cmd/cli/root"
	"github.com/thegorangers/migraine/internal/consts"
)

// Not parallel: the cases use t.Chdir, which the testing package forbids
// combining with t.Parallel.
//
//nolint:paralleltest
func TestRunCreate(t *testing.T) {
	t.Run("flat", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		name := "create_table_world"

		v := viper.New()

		v.Set("dsn", "postgres://postgres:postgres@localhost:5432/service_test?sslmode=disable")

		migraineYaml := `
logger:
  add_source: false
  level: 0
  handler: text
`

		err := os.WriteFile(filepath.Join(tmpDir, consts.MigraineConfigFileName), []byte(migraineYaml), 0o600)
		require.NoError(t, err)

		rootCmd, err := root.NewCommand(v)
		require.NoError(t, err)

		cr, err := create.NewCommand(v)
		require.NoError(t, err)

		rootCmd.AddCommand(cr)

		rootCmd.SetArgs([]string{
			"create",
			"--name", name,
			"--dir", tmpDir,
		})

		err = rootCmd.Execute()
		require.NoError(t, err)

		checkDir(t, tmpDir)

		// Files now have auto-generated timestamp prefix: YYYYMMDDHHMMSS_name.up.sql
		upMatches, err := filepath.Glob(filepath.Join(tmpDir, "*_"+name+".up.sql"))
		require.NoError(t, err)
		assert.Len(t, upMatches, 1, "expected exactly one .up.sql file matching pattern")

		downMatches, err := filepath.Glob(filepath.Join(tmpDir, "*_"+name+".down.sql"))
		require.NoError(t, err)
		assert.Len(t, downMatches, 1, "expected exactly one .down.sql file matching pattern")
	})

	t.Run("with folder", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		name := "add_index"
		folder := "users"

		v := viper.New()

		v.Set("dsn", "postgres://postgres:postgres@localhost:5432/service_test?sslmode=disable")

		migraineYaml := `
logger:
  add_source: false
  level: 0
  handler: text
`

		err := os.WriteFile(filepath.Join(tmpDir, consts.MigraineConfigFileName), []byte(migraineYaml), 0o600)
		require.NoError(t, err)

		rootCmd, err := root.NewCommand(v)
		require.NoError(t, err)

		cr, err := create.NewCommand(v)
		require.NoError(t, err)

		rootCmd.AddCommand(cr)

		rootCmd.SetArgs([]string{
			"create",
			"--name", name,
			"--dir", tmpDir,
			"--folder", folder,
		})

		err = rootCmd.Execute()
		require.NoError(t, err)

		subDir := filepath.Join(tmpDir, folder)
		checkDir(t, subDir)

		// Files should be inside the folder subdirectory
		upMatches, err := filepath.Glob(filepath.Join(subDir, "*_"+name+".up.sql"))
		require.NoError(t, err)
		assert.Len(t, upMatches, 1, "expected exactly one .up.sql file in folder")

		downMatches, err := filepath.Glob(filepath.Join(subDir, "*_"+name+".down.sql"))
		require.NoError(t, err)
		assert.Len(t, downMatches, 1, "expected exactly one .down.sql file in folder")
	})
}

func checkDir(t *testing.T, path string) {
	t.Helper()

	entries, err := os.ReadDir(path)
	if err != nil {
		t.Logf("could not read dir %s: %v", path, err)

		return
	}

	t.Logf("Contents of %s:", path)

	for _, e := range entries {
		t.Logf("- %s", e.Name())
	}

	t.Logf("Total files: %d", len(entries))
}
