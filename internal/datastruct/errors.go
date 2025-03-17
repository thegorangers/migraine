package datastruct

import "errors"

var (
	ErrNoStrategySet = errors.New("no strategy set")
	ErrNoDSNSet      = errors.New("no dsn set")
	ErrNoSourceSet   = errors.New("no source set")
	ErrNoModeSet     = errors.New("no mode set")
)
