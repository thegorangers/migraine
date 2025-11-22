package database_test

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/repositories/changelog"
	"github.com/thegorangers/migraine/internal/repositories/database"
	"github.com/thegorangers/migraine/internal/repositories/local"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
)

func TestMain(m *testing.M) {
	level, _ := strconv.Atoi(os.Getenv("MIGRAINE_LOG_LEVEL"))

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: false,
		Level:     slog.Level(level),
	})))

	goleak.VerifyTestMain(m)
}

func TestDatabase_Execute(t *testing.T) {
	//t.Parallel()

	type args struct {
		ctx context.Context
		p   *domains.Changelog
	}

	pool, err := pgxpool.New(context.Background(), "postgres://postgres:postgres@localhost:5432/service_db?sslmode=disable")
	require.NoErrorf(t, err, "couldn't connect to database: %v", err)
	defer pool.Close()

	newDatabase := database.NewDatabase(migraine.NewRepo(pool))

	newDatabase.
		SetNext(changelog.NewChangelog(
			changelog.WithDirPath("/home/nik/go/src/github.com/thegorangers/migraine/migrations"),
			changelog.WithFileName("changelog.yml"),
		)).
		SetNext(local.NewLocal(local.WithDirPath("/home/nik/go/src/github.com/thegorangers/migraine/migrations")))

	tests := []struct {
		name    string
		repo    *database.Database
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name: "first",
			repo: newDatabase,
			args: args{
				ctx: context.Background(),
			},
			wantErr: assert.NoError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			//t.Parallel()

			err := tt.repo.Execute(tt.args.ctx, tt.args.p)
			if !tt.wantErr(t, err, "Execute() error = %v, wantErr %v", err, tt.wantErr) {
				return
			}
		})
	}
}
