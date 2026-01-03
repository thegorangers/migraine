package create

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/cmd/cli/root"
	"github.com/thegorangers/migraine/internal/datastruct"
)

func TestRunCreate(t *testing.T) {
	t.Skip()

	t.Run("plain", func(t *testing.T) {
		tmpDir := t.TempDir()
		oldWd, _ := os.Getwd()
		os.Chdir(tmpDir)

		defer os.Chdir(oldWd)

		name := "add_user_table"
		customPrefix := time.Now().Format("2006-01-02")
		fullName := customPrefix + name

		v := viper.GetViper()
		if v == nil {
			t.Log("app.Viper is nil")
		}

		migraineYaml := `
logger:
  add_source: false
  level: 0
  handler: text
`

		err := os.WriteFile(filepath.Join(tmpDir, datastruct.MigraineConfigFileName), []byte(migraineYaml), 0o644)
		require.NoError(t, err)

		v.Set("dsn", "postgres://postgres:postgres@localhost:5432/service_test?sslmode=disable")

		rootCmd, err := root.NewCommand(v)
		assert.NoError(t, err)

		cr, err := NewCommand(v)
		rootCmd.AddCommand(cr)

		rootCmd.SetArgs([]string{
			"create",
			"--name", fullName,
			"--dir", tmpDir,
			"--mode", "plain",
		})

		err = rootCmd.Execute()
		assert.NoError(t, err)

		expectedUp := filepath.Join(tmpDir, fullName+".up.sql")
		expectedDown := filepath.Join(tmpDir, fullName+".down.sql")

		checkDir(t, tmpDir)

		for _, path := range []string{expectedUp, expectedDown} {
			_, statErr := os.Stat(path)
			assert.NoError(t, statErr, "expected file does not exist: %s", path)
		}
	})

	t.Run("change-set", func(t *testing.T) {
		tmpDir := t.TempDir()
		oldWd, _ := os.Getwd()
		os.Chdir(tmpDir)

		defer os.Chdir(oldWd)

		cs := "v0.0.1"
		name := "create_table_world"

		v := viper.GetViper()

		if v == nil {
			t.Log("app.Viper is nil")
		}

		v.Set("dsn", "postgres://postgres:postgres@localhost:5432/service_test?sslmode=disable")

		migraineYaml := `
logger:
  add_source: false
  level: 0
  handler: text
`

		err := os.WriteFile(filepath.Join(tmpDir, datastruct.MigraineConfigFileName), []byte(migraineYaml), 0o644)
		require.NoError(t, err)

		rootCmd, err := root.NewCommand(v)
		assert.NoError(t, err)

		cr, err := NewCommand(v)

		assert.NoError(t, err)

		rootCmd.AddCommand(cr)

		rootCmd.SetArgs([]string{
			"create",
			"--name", name,
			"--dir", tmpDir,
			"--mode", "change-set",
			"--change-set", cs,
		})

		t.Logf("Executing command: migraine %s", strings.Join(rootCmd.Flags().Args(), " "))

		err = rootCmd.Execute()
		assert.NoError(t, err)

		base := filepath.Join(tmpDir, cs)

		expectedUp := filepath.Join(base, name+".up.sql")
		expectedDown := filepath.Join(base, name+".down.sql")

		checkDir(t, base)

		for _, path := range []string{expectedUp, expectedDown} {
			_, statErr := os.Stat(path)
			assert.NoError(t, statErr, "expected file does not exist: %s", path)
		}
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
