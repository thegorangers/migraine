package create

import (
	"log/slog"

	"github.com/thegorangers/migraine/internal/consts"
)

// Option configures the Create use case.
type Option interface {
	apply(o *options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

type options struct {
	migrationDir  string
	migrationName string
	changelogFile string
	folder        string // optional subfolder within migrations dir
	logger        *slog.Logger
}

func defaultOptions() options {
	return options{
		migrationDir:  consts.DefaultMigrationDir,
		migrationName: "",
		changelogFile: consts.ChangeLogFileName,
		folder:        "",
		logger:        slog.Default(),
	}
}

// WithMigrationDir sets the migration directory.
func WithMigrationDir(dir string) Option {
	return optionFunc(func(o *options) {
		o.migrationDir = dir
	})
}

// WithMigrationName sets the migration name.
func WithMigrationName(name string) Option {
	return optionFunc(func(o *options) {
		o.migrationName = name
	})
}

// WithChangelogFile sets the changelog file name.
func WithChangelogFile(file string) Option {
	return optionFunc(func(o *options) {
		o.changelogFile = file
	})
}

// WithFolder sets an optional subfolder for visual organization.
func WithFolder(folder string) Option {
	return optionFunc(func(o *options) {
		o.folder = folder
	})
}

// WithLogger sets the logger.
func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}
