package changelogtodb

import (
	"context"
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
	changelog    reconciler.StateGetter
	database     reconciler.StateWriter
	executor     reconciler.MigrationExecutor
	migrationDir string
	tag          string // deploy-time tag
	logger       *slog.Logger
	confirmFunc  PromptFunc[bool]
	beforeApply  func(context.Context) error
	outputWriter io.Writer

	allowMixedRollbackSources bool
}

func defaultOptions() options {
	return options{
		changelog:                 nil,
		database:                  nil,
		executor:                  nil,
		migrationDir:              "",
		tag:                       "",
		logger:                    slog.Default(),
		confirmFunc:               nil,
		beforeApply:               nil,
		outputWriter:              os.Stdout,
		allowMixedRollbackSources: false,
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

// WithAllowMixedRollbackSources permits a rollback to draw some of its down
// migrations from the archived catalogue and the rest from the copies recorded
// at apply time. Off by default: silently mixing reviewed files with frozen
// snapshots hides that the catalogue was pruned.
func WithAllowMixedRollbackSources(v bool) Option {
	return optionFunc(func(o *options) {
		o.allowMixedRollbackSources = v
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

// WithTag sets the deploy-time tag for migration recording.
func WithTag(tag string) Option {
	return optionFunc(func(o *options) {
		o.tag = tag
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

// WithBeforeApply sets a hook run after confirmation and rollback preflight,
// before the first migration action. An empty plan, a declined confirmation
// or a failed rollback preflight never calls it.
func WithBeforeApply(fn func(context.Context) error) Option {
	return optionFunc(func(o *options) {
		o.beforeApply = fn
	})
}

// WithOutputWriter sets the output writer.
func WithOutputWriter(w io.Writer) Option {
	return optionFunc(func(o *options) {
		o.outputWriter = w
	})
}
