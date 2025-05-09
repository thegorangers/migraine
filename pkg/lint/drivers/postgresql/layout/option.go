package layout

import (
	"log/slog"
	"os"
)

type Option interface {
	apply(o *options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

type options struct {
	settings map[string]any
	logger   *slog.Logger
}

func defaultOptions() options {
	return options{
		settings: make(map[string]any),
		//nolint:exhaustruct
		logger: slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		})),
	}
}

func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}

func WithSettings(settings map[string]any) Option {
	return optionFunc(func(o *options) {
		o.settings = settings
	})
}
