package root_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/cmd/cli/root"
)

const testDirFlag = "dir"

// newProbeCommand builds the root command with a minimal subcommand that
// mirrors the real CLI: it binds a local --dir flag and succeeds without
// touching a database or the filesystem.
func newProbeCommand(t *testing.T, v *viper.Viper) *cobra.Command {
	t.Helper()

	rootCmd, err := root.NewCommand(v)
	require.NoError(t, err)

	probeCmd := &cobra.Command{
		Use:  "probe",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	probeCmd.Flags().String(testDirFlag, "", "migrations directory")
	require.NoError(t, v.BindPFlag(testDirFlag, probeCmd.Flags().Lookup(testDirFlag)))

	rootCmd.AddCommand(probeCmd)

	return rootCmd
}

//nolint:paralleltest // uses t.Setenv and t.Chdir
func TestConfigPrecedence(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	cfgYAML := `
dir: from-yaml
logger:
  handler: text
  level: 4
`
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "migraine.yaml"), []byte(cfgYAML), 0o600))

	t.Run("env overrides yaml", func(t *testing.T) {
		t.Setenv("MIGRAINE_DIR", "from-env")
		t.Setenv("MIGRAINE_LOGGER_HANDLER", "json")
		t.Setenv("MIGRAINE_LOGGER_LEVEL", "-4")

		v := viper.New()
		cmd := newProbeCommand(t, v)

		cmd.SetArgs([]string{"probe"})
		require.NoError(t, cmd.Execute())

		assert.Equal(t, "from-env", v.GetString(testDirFlag))
		assert.Equal(t, "json", v.GetString("logger.handler"))
		assert.Equal(t, -4, v.GetInt("logger.level"))
	})

	t.Run("cli flag overrides env", func(t *testing.T) {
		t.Setenv("MIGRAINE_DIR", "from-env")
		t.Setenv("MIGRAINE_LOGGER_HANDLER", "json")
		t.Setenv("MIGRAINE_LOGGER_LEVEL", "-4")

		v := viper.New()
		cmd := newProbeCommand(t, v)

		cmd.SetArgs([]string{"probe", "--dir", "from-cli"})
		require.NoError(t, cmd.Execute())

		assert.Equal(t, "from-cli", v.GetString(testDirFlag))
		// Keys without a CLI override still fall back to the environment.
		assert.Equal(t, "json", v.GetString("logger.handler"))
		assert.Equal(t, -4, v.GetInt("logger.level"))
	})
}

//nolint:paralleltest // uses t.Chdir
func TestExplicitConfigPath(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	customPath := filepath.Join(tmpDir, "configs", "custom.yml")
	require.NoError(t, os.MkdirAll(filepath.Dir(customPath), 0o755))

	cfgYAML := `
dir: from-custom-config
logger:
  handler: text
  level: -4
`
	require.NoError(t, os.WriteFile(customPath, []byte(cfgYAML), 0o600))

	// A conflicting default migraine.yaml must not shadow the explicit path.
	require.NoError(t, os.WriteFile(
		filepath.Join(tmpDir, "migraine.yaml"),
		[]byte("dir: from-default-config\nlogger:\n  handler: json\n"),
		0o600,
	))

	v := viper.New()
	cmd := newProbeCommand(t, v)

	cmd.SetArgs([]string{"probe", "--config", customPath})
	require.NoError(t, cmd.Execute())

	assert.Equal(t, customPath, v.ConfigFileUsed())
	assert.Equal(t, "from-custom-config", v.GetString(testDirFlag))
	assert.Equal(t, "text", v.GetString("logger.handler"))
	assert.Equal(t, -4, v.GetInt("logger.level"))
}

//nolint:paralleltest // uses t.Setenv and t.Chdir
func TestImplicitConfigDiscovery(t *testing.T) {
	t.Run("migraine.yml without config flag", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		cfgYAML := `
dir: from-yml
logger:
  handler: text
  level: 4
`
		require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "migraine.yml"), []byte(cfgYAML), 0o600))

		v := viper.New()
		cmd := newProbeCommand(t, v)

		cmd.SetArgs([]string{"probe"})
		require.NoError(t, cmd.Execute())

		assert.Equal(t, "migraine.yml", filepath.Base(v.ConfigFileUsed()))
		assert.Equal(t, "from-yml", v.GetString(testDirFlag))
		assert.Equal(t, "text", v.GetString("logger.handler"))
	})

	t.Run("MIGRAINE_CONFIG without config flag", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		customPath := filepath.Join(tmpDir, "env-config.yml")
		require.NoError(t, os.WriteFile(customPath, []byte("dir: from-env-config\n"), 0o600))
		t.Setenv("MIGRAINE_CONFIG", customPath)

		v := viper.New()
		cmd := newProbeCommand(t, v)

		cmd.SetArgs([]string{"probe"})
		require.NoError(t, cmd.Execute())

		assert.Equal(t, customPath, v.ConfigFileUsed())
		assert.Equal(t, "from-env-config", v.GetString(testDirFlag))
	})

	t.Run("explicit MIGRAINE_CONFIG matching default disables discovery", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		// migraine.yaml is absent; implicit discovery must not fall back to migraine.yml.
		require.NoError(t, os.WriteFile(
			filepath.Join(tmpDir, "migraine.yml"),
			[]byte("dir: from-yml\nlogger:\n  handler: text\n"),
			0o600,
		))
		t.Setenv("MIGRAINE_CONFIG", "migraine.yaml")

		v := viper.New()
		cmd := newProbeCommand(t, v)

		cmd.SetArgs([]string{"probe"})
		require.NoError(t, cmd.Execute())

		assert.NotEqual(t, "migraine.yml", filepath.Base(v.ConfigFileUsed()))
		assert.Empty(t, v.GetString(testDirFlag))
		assert.Empty(t, v.GetString("logger.handler"))
	})
}

//nolint:paralleltest // uses t.Setenv and t.Chdir
func TestNestedEnvironmentKeys(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	cfgYAML := `
logger:
  handler: text
  level: 4
  add_source: false
`
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "migraine.yaml"), []byte(cfgYAML), 0o600))

	t.Setenv("MIGRAINE_LOGGER_HANDLER", "json")
	t.Setenv("MIGRAINE_LOGGER_LEVEL", "-8")
	t.Setenv("MIGRAINE_LOGGER_ADD_SOURCE", "true")

	v := viper.New()
	cmd := newProbeCommand(t, v)

	cmd.SetArgs([]string{"probe"})
	require.NoError(t, cmd.Execute())

	assert.Equal(t, "json", v.GetString("logger.handler"))
	assert.Equal(t, -8, v.GetInt("logger.level"))
	assert.True(t, v.GetBool("logger.add_source"))
}

//nolint:paralleltest // uses t.Setenv and t.Chdir
func TestUnsupportedSourceFails(t *testing.T) {
	t.Run("cli flag rejects unsupported source", func(t *testing.T) {
		t.Chdir(t.TempDir())

		v := viper.New()
		cmd := newProbeCommand(t, v)

		cmd.SetArgs([]string{"probe", "--source", "s3"})
		err := cmd.Execute()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "s3")
	})

	t.Run("env rejects source typo", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("MIGRAINE_SOURCE", "fil")

		v := viper.New()
		cmd := newProbeCommand(t, v)

		cmd.SetArgs([]string{"probe"})
		err := cmd.Execute()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fil")
	})

	t.Run("yaml rejects unsupported source", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)
		require.NoError(t, os.WriteFile(
			filepath.Join(tmpDir, "migraine.yaml"),
			[]byte("source: s3\n"),
			0o600,
		))

		v := viper.New()
		cmd := newProbeCommand(t, v)

		cmd.SetArgs([]string{"probe"})
		err := cmd.Execute()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "s3")
	})

	t.Run("file source is accepted", func(t *testing.T) {
		t.Chdir(t.TempDir())

		v := viper.New()
		cmd := newProbeCommand(t, v)

		cmd.SetArgs([]string{"probe", "--source", "file"})
		require.NoError(t, cmd.Execute())
		assert.Equal(t, "file", v.GetString(root.SourceFlag))
	})
}
