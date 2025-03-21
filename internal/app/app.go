package app

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5"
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
		repo:  storages.NewRepo(getConnection(v)),
	}
}

func (a *App) GetViper() *viper.Viper {
	return a.viper
}

func (a *App) CreateInitTable(ctx context.Context) error {
	return a.repo.CreateMigraineRevisionsTable(ctx)
}

func (a *App) TerminateApp(ctx context.Context) {
	if err := a.repo.Terminate(ctx); err != nil {
		log.Println("Error terminating app:", err)
	}
}

func getConnection(v *viper.Viper) *pgx.Conn {
	dsnFlag, ok := v.Get(datastruct.DSNFlag).(string)
	if !ok {
		log.Fatal("couldn't parse dsn flag")
	}

	conn, err := pgx.Connect(context.Background(), dsnFlag)
	if err != nil {
		log.Fatal("couldn't connect to database:", err)
	}

	return conn
}
