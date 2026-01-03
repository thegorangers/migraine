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
	_, b, _, _ := runtime.Caller(0)
	curr := filepath.Dir(b)
	root := filepath.Join(curr, "../..")

	// Меняем рабочую директорию
	if err := os.Chdir(root); err != nil {
		panic(err)
	}

	// Запустим все тесты
	code := m.Run()

	// В конце можно вернуть всё на место
	if err := os.Chdir(root); err != nil {
		panic(err)
	}

	// Выходим с кодом завершения
	os.Exit(code)
}

// Основной тестовый случай.
func TestCLIWithSubcommand(t *testing.T) {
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
			cmd := exec.CommandContext(context.Background(), "go", append(base, tt.args...)...)

			// Настраиваем окружение и перехват вывода
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			cmd.Env = os.Environ()

			require.NoError(t, cmd.Run(), "stderr:\n%s", stderr.String())
			require.NotEmpty(t, stdout, stdout.String())
		})
	}
}
