package changelogtodb

import (
	"io"
	"log/slog"
	"os"

	"github.com/thegorangers/migraine/internal/reconciler"
)

// Option configures the Reconciler.
type Option interface {
	apply(o *options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

type options struct {
	changelog     reconciler.StateGetter
	database      reconciler.StateWriter
	executor      reconciler.MigrationExecutor
	migrationDir  string
	logger        *slog.Logger
	confirmFunc   PromptFunc[bool]
	outputWriter  io.Writer
	targetVersion string
}

func defaultOptions() options {
	return options{
		logger:       slog.Default(),
		outputWriter: os.Stdout,
	}
}

// WithChangelog sets the changelog state getter.
func WithChangelog(getter reconciler.StateGetter) Option {
	return optionFunc(func(o *options) {
		o.changelog = getter
	})
}

// WithDatabase sets the database state writer.
func WithDatabase(writer reconciler.StateWriter) Option {
	return optionFunc(func(o *options) {
		o.database = writer
	})
}

// WithExecutor sets the migration executor.
func WithExecutor(executor reconciler.MigrationExecutor) Option {
	return optionFunc(func(o *options) {
		o.executor = executor
	})
}

// WithMigrationDir sets the migration directory.
func WithMigrationDir(dir string) Option {
	return optionFunc(func(o *options) {
		o.migrationDir = dir
	})
}

// WithLogger sets the logger.
func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}

// WithPromptFunc sets the confirmation function.
func WithPromptFunc(fn PromptFunc[bool]) Option {
	return optionFunc(func(o *options) {
		o.confirmFunc = fn
	})
}

// WithOutputWriter sets the output writer.
func WithOutputWriter(w io.Writer) Option {
	return optionFunc(func(o *options) {
		o.outputWriter = w
	})
}

// WithTargetVersion sets the target version.
func WithTargetVersion(version string) Option {
	return optionFunc(func(o *options) {
		o.targetVersion = version
	})
}
