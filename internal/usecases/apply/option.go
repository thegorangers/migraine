package apply

import (
	"context"
	"io"
	"log/slog"
	"os"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/reconciler/poviders/changelogtodb"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
)

// Option configures the Apply use case.
type Option interface {
	apply(o *options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

// TrackingRepository manages the migraine tracking and repair schema.
type TrackingRepository interface {
	// CreateMigraineRevisionsTable ensures the tracking and repair tables exist.
	// Apply calls it only after the migration plan has been confirmed.
	CreateMigraineRevisionsTable(ctx context.Context) error
	BaselineUntaggedRevisions(ctx context.Context, tag string) (int64, error)
}

// MigraineRepo defines the interface for migration repository operations.
type MigraineRepo interface {
	revisions.DBTX
	TrackingRepository
	GetRevisions(ctx context.Context) (*domains.Changelog, error)
	GetRevisionsNewerThanTag(ctx context.Context, tag string) ([]*domains.Migration, error)
	GetDownSQL(ctx context.Context, tag, name string) (string, error)
	ApplyMigrationFromFile(ctx context.Context, tag string, migration *domains.Migration, sqlContent, downSQL string) error
	RollbackMigrationFromFile(ctx context.Context, tag string, migration *domains.Migration, sqlContent string) error
	ListActiveTags(ctx context.Context) ([]string, error)
	// AcquireApplySessionLock serializes concurrent apply invocations via
	// pg_advisory_lock. Blocks until the lock is held; returns a release fn
	// that callers MUST defer to drop the lock and return the conn to the pool.
	AcquireApplySessionLock(ctx context.Context) (release func(), err error)
	// ListRepairOperations returns unresolved non-transactional operations;
	// any entry blocks apply until reconciled via `migraine repair`.
	ListRepairOperations(ctx context.Context) ([]migraine.RepairOperation, error)
}

type options struct {
	migrationDir  string
	changelogFile string
	tag           string // deploy-time tag
	confirmFunc   changelogtodb.PromptFunc[bool]
	repo          MigraineRepo
	logger        *slog.Logger
	// out receives the integrity report. It is not the logger: the report is
	// addressed to whoever is watching the run — a developer's terminal or the
	// Job's log — and reads as a block of text, not as a stream of records.
	out io.Writer

	// historyDir is the archived catalogue of the version actually applied.
	// The operator mounts it at a fixed path; nothing is passed on the command
	// line, so an older migraine image simply ignores a directory it does not
	// look at.
	historyDir string
	// allowMixedRollbackSources permits drawing part of a rollback from the
	// archive and the rest from the copies recorded at apply time.
	allowMixedRollbackSources bool
}

func defaultOptions() options {
	return options{
		migrationDir:              consts.DefaultMigrationDir,
		changelogFile:             consts.ChangeLogFileName,
		tag:                       "",
		confirmFunc:               nil,
		repo:                      nil,
		logger:                    slog.Default(),
		out:                       os.Stdout,
		historyDir:                "",
		allowMixedRollbackSources: false,
	}
}

// WithMigrationDir sets the migration directory.
func WithMigrationDir(dir string) Option {
	return optionFunc(func(o *options) {
		o.migrationDir = dir
	})
}

// WithOutput sets where the migration directory integrity report is written.
func WithOutput(w io.Writer) Option {
	return optionFunc(func(o *options) {
		o.out = w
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

// WithHistoryDir sets the archived catalogue to take down migrations from.
func WithHistoryDir(dir string) Option {
	return optionFunc(func(o *options) {
		o.historyDir = dir
	})
}

// WithAllowMixedRollbackSources permits a rollback served from two sources.
func WithAllowMixedRollbackSources(v bool) Option {
	return optionFunc(func(o *options) {
		o.allowMixedRollbackSources = v
	})
}
