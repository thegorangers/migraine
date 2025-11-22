package database

import (
	"log/slog"
)

type Option interface {
	apply(o *options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

type options struct {
	dirPath string
	logger  *slog.Logger
}

func defaultOptions() options {
	return options{
		//nolint:exhaustruct
		logger: slog.Default(),
	}
}

func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}
