package create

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
	migrationDir    string
	migrationName   string
	changelogFile   string
	targetChangeSet string
	logger          *slog.Logger
}

func defaultOptions() options {
	return options{
		migrationDir:    datastruct.DefaultMigrationDir,
		changelogFile:   datastruct.ChangeLogFileName,
		targetChangeSet: datastruct.DefaultChangeSet,
		logger:          slog.Default(),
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

// WithTargetChangeSet sets the target change-set version.
func WithTargetChangeSet(version string) Option {
	return optionFunc(func(o *options) {
		o.targetChangeSet = version
	})
}

// WithLogger sets the logger.
func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}
