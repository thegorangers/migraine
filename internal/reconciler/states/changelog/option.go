package changelog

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
	migrationDir  string
	changelogFile string

	logger *slog.Logger
}

func defaultOptions() options {
	return options{
		migrationDir:  datastruct.DefaultMigrationDir,
		changelogFile: datastruct.ChangeLogFileName,
		logger:        slog.Default(),
	}
}

// WithMigrationDir sets the migration directory.
func WithMigrationDir(dir string) Option {
	return optionFunc(func(o *options) {
		o.migrationDir = dir
	})
}

// WithChangelogFile sets the changelog file name.
func WithChangelogFile(file string) Option {
	return optionFunc(func(o *options) {
		o.changelogFile = file
	})
}

// WithLogger sets the logger.
func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}
