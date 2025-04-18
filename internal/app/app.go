package app

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/utils/lock"
	"github.com/thegorangers/migraine/pkg/lint"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql"
)

type Repository interface {
	WithTx(ctx context.Context, f func(tx revisions.Querier) error, opts pgx.TxOptions) error

	CreateMigraineRevisionsTable(ctx context.Context) error
	GetMigraineRevisions(ctx context.Context) (*datastruct.Revision, error)
}

type App struct {
	viper *viper.Viper
	repo  Repository
}

func NewApp(v *viper.Viper, repo Repository) *App {
	return &App{
		viper: v,
		repo:  repo,
	}
}

func (a *App) GetViper() *viper.Viper {
	return a.viper
}

func (a *App) CreateInitTable(ctx context.Context) error {
	return a.repo.CreateMigraineRevisionsTable(ctx)
}

func (a *App) MigrateUp(ctx context.Context, v *viper.Viper) error {
	if err := a.Lint(ctx, v); err != nil {
		return err
	}

	lastDbRevision, err := a.repo.GetMigraineRevisions(ctx)
	if err != nil {
		return err
	}

	_ = lastDbRevision

	lockFileLines, err := lock.ReadLockFile(ctx)
	if err != nil {
		return err
	}

	_ = lockFileLines

	// TODO validate last revision

	// TODO entry point decision

	// TODO construct migration (plain | change_set)

	// TODO execute migration

	// TODO fixate revision in DB & lockfile

	return nil
}

func (a *App) MigrateDown(ctx context.Context, v *viper.Viper) error {
	// if err := a.Lint(ctx, v); err != nil {
	// 	return err
	// }

	lastDbRevision, err := a.repo.GetMigraineRevisions(ctx)
	if err != nil {
		return err
	}

	_ = lastDbRevision

	lockFileLines, err := lock.ReadLockFile(ctx)
	if err != nil {
		return err
	}

	_ = lockFileLines

	// TODO validate last revision

	// TODO entry point decision

	// TODO construct migration (plain | change_set)

	// TODO execute migration

	// TODO fixate revision in DB & lockfile

	return nil
}

func (a *App) Lint(ctx context.Context, v *viper.Viper) error {
	var lintSettings map[string]map[string]any
	if err := v.UnmarshalKey("linters", &lintSettings); err != nil {
		return err
	}

	linter := lint.NewLinter(
		lint.WithDirectory(v.GetString("dir")),
		lint.WithDriver("postgresql", postgresql.NewDriver(lintSettings, slog.Default())),
		lint.WithLogger(slog.Default()),
	)

	if _err := linter.Lint(ctx); _err != nil {
		return _err
	}

	slog.Default().InfoContext(ctx, "Lint complete successfully!")

	return nil
}
