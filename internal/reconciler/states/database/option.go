package database

import (
	"log/slog"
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
	logger *slog.Logger
	// historyDir is the archived catalogue of the version actually applied,
	// mounted by the operator. Empty means none is available and the copy
	// recorded at apply time is all there is.
	historyDir string
}

func defaultOptions() options {
	return options{
		logger:     slog.Default(),
		historyDir: "",
	}
}

// WithLogger sets the logger.
func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}

// WithHistoryDir points at the archived catalogue to take down migrations
// from, in preference to the copy recorded at apply time.
func WithHistoryDir(dir string) Option {
	return optionFunc(func(o *options) {
		o.historyDir = dir
	})
}
