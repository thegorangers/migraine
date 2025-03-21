package app

import (
	"context"

	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/cmd/cli/root"
	"github.com/thegorangers/migraine/internal/storages"
)

type App struct {
	Viper *viper.Viper
	repo  *storages.Repo
}

func NewApp(v *viper.Viper) *App {
	return &App{
		Viper: v,
		repo:  storages.NewRepo(),
	}
}

func (a *App) CreateInitTable(ctx context.Context) error {
	return a.repo.CreateMigraineRevisionsTable(ctx, a.Viper.GetString(root.DSNFlag))
}
