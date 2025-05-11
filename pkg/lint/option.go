package lint

import (
	"context"
	"log/slog"

	"github.com/spf13/afero"

	"github.com/thegorangers/migraine/internal/datastruct"
)

type Option interface {
	apply(o *options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

type Driver interface {
	Lint(ctx context.Context, path, input string) error
}

type options struct {
	dir     string
	fs      afero.Fs
	drivers map[string]Driver
	logger  *slog.Logger
}

func defaultOptions() options {
	return options{
		dir:     datastruct.DefaultMigrationDir,
		fs:      afero.NewOsFs(),
		drivers: make(map[string]Driver),
		logger:  slog.Default(),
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

func WithDriver(name string, d Driver) Option {
	return optionFunc(func(o *options) {
		o.drivers[name] = d
	})
}

func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}
