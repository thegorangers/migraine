package app

import (
	"context"

	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/storages"
)

type App struct {
	viper *viper.Viper
	repo  *storages.Repo
}

func NewApp(v *viper.Viper) *App {
	return &App{
		viper: v,
		repo:  storages.NewRepo(),
	}
}

func (a *App) CreateInitTable(ctx context.Context) error {
	return a.repo.CreateInitTable(ctx, a.viper.GetString(datastruct.DSNFlag))
}
