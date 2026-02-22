package apply

import (
	"context"
	"log/slog"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/reconciler/poviders/changelogtodb"
)

// Option configures the Apply use case.
type Option interface {
	apply(o *options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

// MigraineRepo defines the interface for migration repository operations.
//
//nolint:interfacebloat // cohesive migration repo interface — all methods relate to revision management
type MigraineRepo interface {
	// Implements database.RevisionRepository
	revisions.DBTX
	GetRevisions(ctx context.Context) (*domains.Changelog, error)
	GetRevisionsNewerThanTag(ctx context.Context, tag string) ([]*domains.Migration, error)
	ApplyMigrationFromFile(ctx context.Context, tag string, migration *domains.Migration, sqlContent string) error
	RollbackMigrationFromFile(ctx context.Context, tag string, migration *domains.Migration, sqlContent string) error

	// Migration execution
	ExecMigration(ctx context.Context, migration string, isTxQuery bool) error

	// Revision management
	InsertRevision(ctx context.Context, params *revisions.InsertRevisionParams) error
	DeleteRevision(ctx context.Context, params *revisions.DeleteRevisionParams) error

	// Implements changelogtodb.SQLExecutor interface
	ExecSQL(ctx context.Context, sql string, inTransaction bool) error
	RecordMigration(ctx context.Context, tag, name, checksum string) error
	DeleteMigration(ctx context.Context, tag, name string) error
}

type options struct {
	migrationDir  string
	changelogFile string
	tag           string // deploy-time tag
	confirmFunc   changelogtodb.PromptFunc[bool]
	repo          MigraineRepo
	logger        *slog.Logger
}

func defaultOptions() options {
	return options{
		migrationDir:  consts.DefaultMigrationDir,
		changelogFile: consts.ChangeLogFileName,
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

// WithTag sets the deploy-time tag for migration recording.
func WithTag(tag string) Option {
	return optionFunc(func(o *options) {
		o.tag = tag
	})
}

// WithConfirmFunc sets the confirmation function.
func WithConfirmFunc(fn changelogtodb.PromptFunc[bool]) Option {
	return optionFunc(func(o *options) {
		o.confirmFunc = fn
	})
}

// WithLogger sets the logger.
func WithLogger(logger *slog.Logger) Option {
	return optionFunc(func(o *options) {
		o.logger = logger
	})
}

// WithRepo sets the migraine repository.
func WithRepo(repo MigraineRepo) Option {
	return optionFunc(func(o *options) {
		o.repo = repo
	})
}
