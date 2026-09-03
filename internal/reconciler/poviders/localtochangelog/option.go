package localtochangelog

import (
	"log/slog"

	"github.com/thegorangers/migraine/internal/reconciler"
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
	getter reconciler.StateGetter
	writer reconciler.StateWriter

	// migrationDir is needed to verify a recorded hash against the file it
	// covers, rather than comparing hash strings that may name different
	// algorithms.
	migrationDir string

	logger *slog.Logger
}

func defaultOptions() options {
	return options{
		getter:       nil,
		writer:       nil,
		migrationDir: "",
		logger:       slog.Default(),
	}
}

// WithStateGetter ...
func WithStateGetter(getter reconciler.StateGetter) Option {
	return optionFunc(func(o *options) {
		o.getter = getter
	})
}

// WithStateWriter ...
func WithStateWriter(writer reconciler.StateWriter) Option {
	return optionFunc(func(o *options) {
		o.writer = writer
	})
}

// WithLogger sets the logger.
func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}

// WithMigrationDir sets the directory holding the migration files.
func WithMigrationDir(dir string) Option {
	return optionFunc(func(o *options) {
		o.migrationDir = dir
	})
}
