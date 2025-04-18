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
	base := []string{"run", "./..."}

	for _, tt := range []struct {
		name string
		ctx  context.Context
		args []string
		out  string
	}{
		{
			name: "lint with test directory",
			ctx:  context.Background(),
			args: []string{"lint", "--dir", "tests/migrations"},
			out: `create table if not exists migraine_log (
        id varchar(128) primary key,
        name varchar(128) not null,
        checksum varchar(256) not null unique,
        version varchar(64) not null,
        created_at timestamptz not null default now(),
        deleted_at timestamptz not null default now()
);

`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.CommandContext(context.Background(), "go", append(base, tt.args...)...)

			// Настраиваем окружение и перехват вывода
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			cmd.Env = os.Environ()

			// Проверяем результат
			require.NoError(t, cmd.Run(), "stderr:\n%s", stderr.String())
			require.Equal(t, stdout.String(), tt.out)
		})
	}
}
