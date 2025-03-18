package storages

import (
	"github.com/thegorangers/migraine/internal/storages/migraine"
)

type Container struct {
	Migraine *migraine.Repo
}

func NewContainer() *Container {
	return &Container{
		Migraine: migraine.NewRepo(),
	}
}
