package apply

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/thegorangers/migraine/internal/reconciler"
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
	err := uc.syncLocalToChangelog(ctx)
	if err != nil {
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

	// Step 4: Decide which direction we are going before changing anything.
	//
	// The direction is a function of what the database currently holds, so any
	// write performed before deciding can change the answer. Baselining first
	// did exactly that: it stamped untagged rows with the target tag, which
	// moved the anchor past the rows that were newer than it, and a rollback
	// turned into "Database is up to date" with nothing rolled back.
	rollingBack, err := uc.isRollback(ctx)
	if err != nil {
		return err
	}

	if rollingBack {
		err := uc.assertCatalogMatchesTag(ctx)
		if err != nil {
			return err
		}

		return uc.syncChangelogToDatabase(ctx)
	}

	// Step 5: Baseline only on the way forward. Tagging previously untagged
	// rows is how a future rollback finds them; doing it while rolling back
	// would rewrite the very set being rolled back.
	if uc.opts.tag != "" {
		count, bErr := uc.opts.repo.BaselineUntaggedRevisions(ctx, uc.opts.tag)
		if bErr != nil {
			return fmt.Errorf("failed to baseline untagged revisions: %w", bErr)
		}

		if count > 0 {
			uc.opts.logger.InfoContext(ctx, "Baseline: tagged untagged revisions",
				"count", count, "tag", uc.opts.tag)
		}
	}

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
		ltc.WithMigrationDir(uc.opts.migrationDir),
		ltc.WithLogger(uc.opts.logger),
	)

	localResult, err := localToChangelog.Reconcile(ctx)
	if err != nil {
		return err
	}

	if localResult.HasActions() {
		uc.opts.logger.InfoContext(ctx, "Syncing local files to changelog")

		_err := localToChangelog.Apply(ctx, localResult)
		if _err != nil {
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
		database.WithHistoryDir(uc.opts.historyDir),
	)

	if uc.opts.tag != "" {
		uc.opts.logger.InfoContext(ctx, "Applying migrations with deploy tag", "tag", uc.opts.tag)
	}

	// Build reconciler options
	reconcilerOpts := []changelogtodb.Option{
		changelogtodb.WithChangelog(changelogProvider),
		changelogtodb.WithDatabase(dbProvider),
		changelogtodb.WithMigrationDir(uc.opts.migrationDir),
		changelogtodb.WithTag(uc.opts.tag),
		changelogtodb.WithAllowMixedRollbackSources(uc.opts.allowMixedRollbackSources),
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

// isRollback reports whether this run has to undo migrations rather than apply
// them, and refuses outright when the target tag is unknown to this database.
//
// Without the second half, an unknown tag makes the anchor subquery return
// NULL, the rollback set comes back empty, and the run quietly proceeds
// forwards — the opposite of what an emergency rollback was asked to do.
func (uc *UseCase) isRollback(ctx context.Context) (bool, error) {
	if uc.opts.tag == "" {
		return false, nil
	}

	newer, err := uc.opts.repo.GetRevisionsNewerThanTag(ctx, uc.opts.tag)
	if err != nil {
		return false, fmt.Errorf("failed to inspect revisions newer than tag %s: %w", uc.opts.tag, err)
	}

	if len(newer) > 0 {
		uc.opts.logger.InfoContext(ctx, "Rolling back migrations newer than target tag",
			"tag", uc.opts.tag, "count", len(newer))

		return true, nil
	}

	// An unknown tag on its own means nothing: every release carries a tag
	// this database has not seen yet — that is what a release is. What makes
	// an unknown tag suspicious is the database being *ahead* of the
	// catalogue, because that is the shape of a rollback aimed at a version
	// this database never had, and the anchor query cannot tell that apart
	// from "nothing is newer" once MAX() returns NULL.
	ahead, err := uc.revisionsAbsentFromCatalogue(ctx)
	if err != nil {
		return false, err
	}

	if len(ahead) == 0 {
		return false, nil
	}

	known, err := uc.opts.repo.ListActiveTags(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to list applied tags: %w", err)
	}

	if len(known) > 0 && !slices.Contains(known, uc.opts.tag) {
		return false, fmt.Errorf(
			"tag %q was never applied to this database (known tags: %s), and the database holds "+
				"%d revision(s) the migration directory does not describe (%s). Rolling back to a "+
				"tag this database never had would leave those applied with nothing to undo them",
			uc.opts.tag, strings.Join(known, ", "), len(ahead), strings.Join(ahead, ", "),
		)
	}

	return false, nil
}

// assertCatalogMatchesTag refuses a rollback whose migration directory belongs
// to a newer release than the tag being rolled back to.
//
// Rolling back normally means deploying the older image, whose catalogue holds
// only the migrations of that release. When the catalogue instead comes from a
// separate source — the operator's configMap mode, or a run from a working
// tree — it can describe a release the tag predates. The two inputs then
// contradict each other, and every available behaviour is wrong in some way:
// applying resurrects what is being undone, skipping hides a migration that
// never ran. Refusing is the only answer that cannot mislead.
func (uc *UseCase) assertCatalogMatchesTag(ctx context.Context) error {
	changelogProvider := changelog.NewStateProvider(
		changelog.WithMigrationDir(uc.opts.migrationDir),
		changelog.WithChangelogFile(uc.opts.changelogFile),
		changelog.WithLogger(uc.opts.logger),
	)

	changelogState, err := changelogProvider.GetState(ctx)
	if err != nil {
		return fmt.Errorf("failed to read changelog: %w", err)
	}

	dbState, err := uc.opts.repo.GetRevisions(ctx)
	if err != nil {
		return fmt.Errorf("failed to read applied revisions: %w", err)
	}

	unknown := reconciler.ComputeDiff(changelogState, dbState).Added
	if len(unknown) == 0 {
		return nil
	}

	names := make([]string, 0, len(unknown))
	for _, entry := range unknown {
		names = append(names, entry.Migration.Name)
	}

	return fmt.Errorf(
		"the migration directory and the target tag describe different releases: "+
			"rolling back to %q, but the directory contains %d migration(s) this database "+
			"has never applied (%s). A rollback expects the catalogue of the release being "+
			"rolled back to",
		uc.opts.tag, len(names), strings.Join(names, ", "),
	)
}

// revisionsAbsentFromCatalogue names revisions recorded in the database that
// the migration directory does not describe.
func (uc *UseCase) revisionsAbsentFromCatalogue(ctx context.Context) ([]string, error) {
	changelogProvider := changelog.NewStateProvider(
		changelog.WithMigrationDir(uc.opts.migrationDir),
		changelog.WithChangelogFile(uc.opts.changelogFile),
		changelog.WithLogger(uc.opts.logger),
	)

	changelogState, err := changelogProvider.GetState(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to read changelog: %w", err)
	}

	dbState, err := uc.opts.repo.GetRevisions(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to read applied revisions: %w", err)
	}

	removed := reconciler.ComputeDiff(changelogState, dbState).Removed

	names := make([]string, 0, len(removed))
	for _, entry := range removed {
		names = append(names, entry.Migration.Name)
	}

	return names, nil
}
