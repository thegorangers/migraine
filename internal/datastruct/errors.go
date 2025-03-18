package datastruct

import (
	"errors"
)

var (
	ErrEmptyURL = errors.New("empty URL")
	ErrNoScheme = errors.New("empty scheme")

	ErrNoDBConnection = errors.New("no db connection")
)
