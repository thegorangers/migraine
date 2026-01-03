package local

import (
	"log/slog"

	"github.com/thegorangers/migraine/internal/datastruct"
)

// Option configures the Apply use case.
type Option interface {
	apply(o *options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

type options struct {
	migrationDir string

	logger *slog.Logger
}

func defaultOptions() options {
	return options{
		migrationDir: datastruct.DefaultMigrationDir,
		logger:       slog.Default(),
	}
}

// WithMigrationDir sets the migration directory.
func WithMigrationDir(dir string) Option {
	return optionFunc(func(o *options) {
		o.migrationDir = dir
	})
}

// WithLogger sets the logger.
func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}
