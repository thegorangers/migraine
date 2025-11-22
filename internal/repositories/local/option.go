package local

import (
	"log/slog"

	"github.com/thegorangers/migraine/internal/datastruct"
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
		dirPath: datastruct.DefaultMigrationDir,
		//nolint:exhaustruct
		logger: slog.Default(),
	}
}

func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}

func WithDirPath(dp string) Option {
	return optionFunc(func(o *options) {
		o.dirPath = dp
	})
}
