package changelog_test

import (
	"log/slog"
	"os"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/goleak"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/repositories/changelog"
	"github.com/thegorangers/migraine/internal/repositories/local"
)

func TestMain(m *testing.M) {
	level, _ := strconv.Atoi(os.Getenv("MIGRAINE_LOG_LEVEL"))

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: false,
		Level:     slog.Level(level),
	})))

	goleak.VerifyTestMain(m)
}

func TestLocal_Execute(t *testing.T) {
	t.Parallel()

	type args struct {
		p *domains.Changelog
	}

	newChangelog := changelog.NewChangelog(
		changelog.WithDirPath("/home/nik/go/src/github.com/thegorangers/migraine/migrations"),
		changelog.WithFileName("changelog.yml"),
	)

	newLocal := local.NewLocal(local.WithDirPath("/home/nik/go/src/github.com/thegorangers/migraine/migrations"))
	newChangelog.SetNext(newLocal)

	tests := []struct {
		name    string
		repo    *changelog.Changelog
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:    "first",
			repo:    newChangelog,
			args:    args{},
			wantErr: assert.NoError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.repo.Execute(tt.args.p)
			if !tt.wantErr(t, err, "Execute() error = %v, wantErr %v", err, tt.wantErr) {
				return
			}
		})
	}
}
