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

	logger *slog.Logger
}

func defaultOptions() options {
	return options{
		logger: slog.Default(),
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
