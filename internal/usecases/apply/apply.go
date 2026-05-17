package apply

import (
	"context"
	"fmt"

	"github.com/thegorangers/migraine/internal/reconciler/poviders/changelogtodb"
	ltc "github.com/thegorangers/migraine/internal/reconciler/poviders/localtochangelog"
	"github.com/thegorangers/migraine/internal/reconciler/states/changelog"
	"github.com/thegorangers/migraine/internal/reconciler/states/database"
	"github.com/thegorangers/migraine/internal/reconciler/states/local"
)

// UseCase handles synchronization between ltc files, changelog, and changelogtodb.
type UseCase struct {
	opts options
}

// New creates a new apply use case.
func New(opts ...Option) *UseCase {
	o := defaultOptions()
	for _, opt := range opts {
		opt.apply(&o)
	}

	return &UseCase{
		opts: o,
	}
}

// Execute performs the synchronization.
// Applies all pending migrations (brings database up to date with changelog).
func (uc *UseCase) Execute(ctx context.Context) error {
	// Step 1: Sync local files to changelog
	if err := uc.syncLocalToChangelog(ctx); err != nil {
		return err
	}

	// Step 2: If no database connection, stop here
	if uc.opts.repo == nil {
		uc.opts.logger.InfoContext(ctx, "Syncing local files to changelog only")

		return nil
	}

	// Step 3: Serialize concurrent apply runs via session-scoped advisory lock.
	// See docs/concurrency.md. Blocks if another session holds the lock; the
	// loser then re-reads the changelog and finds nothing to apply.
	release, err := uc.opts.repo.AcquireApplySessionLock(ctx)
	if err != nil {
		return fmt.Errorf("acquire apply lock: %w", err)
	}
	defer release()

	// Step 4: Sync changelog to database
	return uc.syncChangelogToDatabase(ctx)
}

// syncLocalToChangelog syncs local migration files to changelog
func (uc *UseCase) syncLocalToChangelog(ctx context.Context) error {
	localProvider := local.NewStateProvider(
		local.WithMigrationDir(uc.opts.migrationDir),
		local.WithLogger(uc.opts.logger),
	)
	changelogProvider := changelog.NewStateProvider(
		changelog.WithMigrationDir(uc.opts.migrationDir),
		changelog.WithChangelogFile(uc.opts.changelogFile),
		changelog.WithLogger(uc.opts.logger),
	)

	localToChangelog := ltc.NewReconciler(
		ltc.WithStateGetter(localProvider),
		ltc.WithStateWriter(changelogProvider),
		ltc.WithLogger(uc.opts.logger),
	)

	localResult, err := localToChangelog.Reconcile(ctx)
	if err != nil {
		return err
	}

	if localResult.HasActions() {
		uc.opts.logger.InfoContext(ctx, "Syncing local files to changelog")

		if _err := localToChangelog.Apply(ctx, localResult); _err != nil {
			return _err
		}
	}

	return nil
}

// syncChangelogToDatabase syncs changelog to database
func (uc *UseCase) syncChangelogToDatabase(ctx context.Context) error {
	uc.opts.logger.InfoContext(ctx, "Starting full synchronization")

	changelogProvider := changelog.NewStateProvider(
		changelog.WithMigrationDir(uc.opts.migrationDir),
		changelog.WithChangelogFile(uc.opts.changelogFile),
		changelog.WithLogger(uc.opts.logger),
	)

	dbProvider := database.NewStateProvider(
		uc.opts.repo,
		uc.opts.migrationDir,
		uc.opts.logger,
		database.WithLogger(uc.opts.logger),
	)

	if uc.opts.tag != "" {
		uc.opts.logger.InfoContext(ctx, "Applying migrations with deploy tag", "tag", uc.opts.tag)
	}

	// Baseline: tag any untagged revisions so rollback works.
	if uc.opts.tag != "" {
		count, bErr := uc.opts.repo.BaselineUntaggedRevisions(ctx, uc.opts.tag)
		if bErr != nil {
			return fmt.Errorf("failed to baseline untagged revisions: %w", bErr)
		}
		if count > 0 {
			uc.opts.logger.InfoContext(ctx, "Baseline: tagged untagged revisions", "count", count, "tag", uc.opts.tag)
		}
	}

	// Build reconciler options
	reconcilerOpts := []changelogtodb.Option{
		changelogtodb.WithChangelog(changelogProvider),
		changelogtodb.WithDatabase(dbProvider),
		changelogtodb.WithMigrationDir(uc.opts.migrationDir),
		changelogtodb.WithTag(uc.opts.tag),
		changelogtodb.WithLogger(uc.opts.logger),
	}

	// Set confirmation function
	if uc.opts.confirmFunc != nil {
		reconcilerOpts = append(reconcilerOpts, changelogtodb.WithPromptFunc(uc.opts.confirmFunc))
	} else {
		reconcilerOpts = append(reconcilerOpts, changelogtodb.WithPromptFunc(func(_ context.Context) bool { return true }))
	}

	changelogToDB := changelogtodb.NewReconciler(reconcilerOpts...)

	// Reconcile and apply
	result, err := changelogToDB.Reconcile(ctx)
	if err != nil {
		return err
	}

	if !result.HasActions() {
		uc.opts.logger.InfoContext(ctx, "Database is already up to date")

		return nil
	}

	return changelogToDB.Apply(ctx, result)
}
