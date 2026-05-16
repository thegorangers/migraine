package policy

import "log/slog"

type Option interface {
	apply(*options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) { f(o) }

type options struct {
	logger   *slog.Logger
	settings map[string]any
}

func defaultOptions() options {
	return options{logger: slog.Default()}
}

func WithLogger(l *slog.Logger) Option {
	return optionFunc(func(o *options) { o.logger = l })
}

func WithSettings(s map[string]any) Option {
	return optionFunc(func(o *options) { o.settings = s })
}
