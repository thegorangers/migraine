package app

import (
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/storages"
)

type App struct {
	Viper    *viper.Viper
	Storages *storages.Container
}

func NewApp(v *viper.Viper) *App {
	return &App{
		Viper:    v,
		Storages: storages.NewContainer(),
	}
}
