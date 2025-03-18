package app

import (
	"github.com/spf13/cobra"

	"github.com/thegorangers/migraine/internal/drivers"
)

type App struct {
	Drivers  *drivers.Drivers
	Commands map[string]*cobra.Command
}

func InitApp() *App {
	return &App{
		Drivers:  drivers.NewDrivers(),
		Commands: map[string]*cobra.Command{},
	}
}
