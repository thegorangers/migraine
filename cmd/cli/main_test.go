package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	_, b, _, _ := runtime.Caller(0) //nolint:dogsled // runtime.Caller's shape is fixed; only the file is needed
	curr := filepath.Dir(b)
	root := filepath.Join(curr, "../..")

	// Change working directory to project root
	err := os.Chdir(root)
	if err != nil {
		panic(err)
	}

	// Run all tests
	code := m.Run()

	// Restore working directory
	err = os.Chdir(root)
	if err != nil {
		panic(err)
	}

	// Exit with test result code
	os.Exit(code)
}

// TestCLIWithSubcommand tests CLI commands via subprocess.
func TestCLIWithSubcommand(t *testing.T) {
	t.Parallel()

	t.Skip()

	base := []string{"run", "./..."}

	for _, tt := range []struct {
		name string
		ctx  context.Context
		args []string
	}{
		{
			name: "lint with test directory",
			ctx:  context.Background(),
			args: []string{"lint", "--dir", "tests/migrations/v0.0.0"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// G204: the arguments come from this table, not from input.
			cmd := exec.CommandContext(context.Background(), "go", append(base, tt.args...)...) //nolint:gosec

			// Set up environment and capture output
			var stdout, stderr bytes.Buffer

			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			cmd.Env = os.Environ()

			require.NoError(t, cmd.Run(), "stderr:\n%s", stderr.String())
			require.NotEmpty(t, stdout, stdout.String())
		})
	}
}
