package lint

import (
	"log/slog"
	"os"

	"github.com/spf13/afero"

	"github.com/thegorangers/migraine/pkg/lint/drivers"
)

type Option interface {
	apply(o *options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

type options struct {
	dir     string
	fs      afero.Fs
	drivers map[string]drivers.Linter
	logger  *slog.Logger
}

func defaultOptions() options {
	return options{
		dir:     "migrations",
		fs:      afero.NewOsFs(),
		drivers: make(map[string]drivers.Linter),
		//nolint:exhaustruct
		logger: slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		})),
	}
}

func WithDirectory(dir string) Option {
	return optionFunc(func(o *options) {
		o.dir = dir
	})
}

func WithFileSystem(fs afero.Fs) Option {
	return optionFunc(func(o *options) {
		o.fs = fs
	})
}

func WithDriver(name string, d drivers.Linter) Option {
	return optionFunc(func(o *options) {
		o.drivers[name] = d
	})
}

func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}
