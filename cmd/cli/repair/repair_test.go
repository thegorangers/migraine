package repair_test

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/cmd/cli/repair"
	"github.com/thegorangers/migraine/cmd/cli/root"
)

func TestRepairCommandStructure(t *testing.T) {
	t.Parallel()

	cmd, err := repair.NewCommand(viper.New())
	require.NoError(t, err)
	assert.Equal(t, "repair", cmd.Name())
	assert.True(t, cmd.SilenceErrors)
	assert.True(t, cmd.SilenceUsage)

	listCmd, _, err := cmd.Find([]string{"list"})
	require.NoError(t, err)
	assert.Equal(t, "list", listCmd.Name())

	resolveCmd, _, err := cmd.Find([]string{"resolve"})
	require.NoError(t, err)
	assert.Equal(t, "resolve", resolveCmd.Name())
	assert.NotNil(t, resolveCmd.Flags().Lookup("id"))
	assert.NotNil(t, resolveCmd.Flags().Lookup("outcome"))
	assert.NotNil(t, resolveCmd.Flags().Lookup("yes"))
	assert.Equal(t, "y", resolveCmd.Flags().Lookup("yes").Shorthand)
}

func TestRepairResolve_RejectsInvalidInputBeforeConnecting(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"resolve", "--outcome", "completed"},
		{"resolve", "--id", "0002_concurrent_up", "--outcome", "completed"},
		{"resolve", "--id", "not-a-uuid", "--outcome", "completed"},
		{"resolve", "--id", uuid.NewString(), "--outcome", "done"},
		{"resolve", "--id", uuid.NewString()},
	} {
		v := viper.New()
		v.Set("dsn", "postgres://127.0.0.1:1/unreachable?sslmode=disable&connect_timeout=1")

		rootCmd, err := root.NewCommand(v)
		require.NoError(t, err)

		cmd, err := repair.NewCommand(v)
		require.NoError(t, err)

		rootCmd.AddCommand(cmd)
		rootCmd.SetArgs(append([]string{"repair"}, args...))
		rootCmd.SetOut(&bytes.Buffer{})
		rootCmd.SetErr(&bytes.Buffer{})

		err = rootCmd.Execute()
		require.Error(t, err, "args %v must be rejected before opening a connection", args)
		assert.NotContains(t, err.Error(), "failed to connect")
	}
}
