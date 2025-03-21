package app

import (
	"context"
	"log"

	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/cmd/cli/root"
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

func (a *App) GetViper() *viper.Viper {
	return a.viper
}

func (a *App) CreateInitTable(ctx context.Context) error {
	return a.repo.CreateMigraineRevisionsTable(ctx, a.viper.GetString(root.DSNFlag))
}

func (a *App) TerminateApp(ctx context.Context) {
	if err := a.repo.Terminate(ctx); err != nil {
		log.Println("Error terminating app:", err)
	}
}
