package app

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datasource/initcmd"
)

type Repository interface {
	WithTx(ctx context.Context, f func(tx initcmd.Querier) error, opts pgx.TxOptions) error

	CreateMigraineRevisionsTable(ctx context.Context) error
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

func (a *App) MigrateUp(ctx context.Context) error {
	_ = ctx
	return nil
}
