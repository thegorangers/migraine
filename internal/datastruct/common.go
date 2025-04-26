package datastruct

import (
	"time"
)

type Revision struct {
	ID        string
	Tag       string
	Name      string
	Checksum  string
	Version   string
	CreatedAt time.Time
	DeletedAt time.Time
}

type Migration struct {
}
