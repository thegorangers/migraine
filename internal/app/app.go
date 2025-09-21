package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datasource/goose_revisions"
	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/pkg/lint"
)

type MigraineRepository interface {
	WithTx(ctx context.Context, f func(tx revisions.Querier) error, opts pgx.TxOptions) error

	CreateMigraineRevisionsTable(ctx context.Context) error
	GetMigraineRevisions(ctx context.Context) (datastruct.MigraineRevisions, error)

	ExecMigration(ctx context.Context, migration string, isTxQuery bool) error
	SaveDbChangeSet(ctx context.Context, changeSet *datastruct.ChangeSet) error
	DeleteDbChangeSet(ctx context.Context, changeSet string) error
}

type GooseRepository interface {
	WithTx(ctx context.Context, f func(tx goose_revisions.Querier) error, opts pgx.TxOptions) error

	GetGooseRevisions(ctx context.Context) ([]*datastruct.GooseRevision, error)
}

type App struct {
	viper        *viper.Viper
	migraineRepo MigraineRepository
	gooseRepo    GooseRepository
}

func NewApp(v *viper.Viper, migraineRepo MigraineRepository, gooseRepo GooseRepository) *App {
	return &App{
		viper:        v,
		migraineRepo: migraineRepo,
		gooseRepo:    gooseRepo,
	}
}

func (a *App) GetViper() *viper.Viper {
	return a.viper
}

func (a *App) GetStringConfigByKey(key string) (string, error) {
	var val string
	if val = a.viper.GetString(key); val == datastruct.EmptyString {
		return val, fmt.Errorf("config key %s not found", key)
	}

	return val, nil
}

func (a *App) GetBoolConfigByKey(key string) bool {
	return a.viper.GetBool(key)
}

func (a *App) CreateInitTable(ctx context.Context) error {
	return a.migraineRepo.CreateMigraineRevisionsTable(ctx)
}

func (a *App) Lint(ctx context.Context, v *viper.Viper, linter *lint.Linter) error {
	if _err := linter.Lint(ctx); _err != nil {
		return _err
	}

	slog.Default().InfoContext(ctx, "Lint complete successfully!")

	return nil
}
