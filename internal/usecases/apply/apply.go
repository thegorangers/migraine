package apply

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/thegorangers/migraine/internal/integrity"
	"github.com/thegorangers/migraine/internal/reconciler"
	"github.com/thegorangers/migraine/internal/reconciler/poviders/changelogtodb"
	"github.com/thegorangers/migraine/internal/reconciler/states/changelog"
	"github.com/thegorangers/migraine/internal/reconciler/states/database"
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
	// Step 1: With no database, there is nothing to apply — report what the
	// directory looks like and stop. This used to reconcile the directory INTO
	// changelog.yml; see checkIntegrity for why it no longer writes anything.
	if uc.opts.repo == nil {
		return uc.checkIntegrity(ctx)
	}

	// Step 2: Serialize concurrent apply runs via session-scoped advisory lock.
	// See docs/concurrency.md. Blocks if another session holds the lock; the
	// loser then re-reads the changelog and finds nothing to apply.
	release, err := uc.opts.repo.AcquireApplySessionLock(ctx)
	if err != nil {
		return fmt.Errorf("acquire apply lock: %w", err)
	}
	defer release()

	// Step 2b: Refuse to plan or execute any SQL while a previous
	// non-transactional UP/DOWN left an unresolved repair marker. Running
	// under the advisory lock guarantees no concurrent apply can race the
	// check or clear the marker underneath us.
	repairs, err := uc.opts.repo.ListRepairOperations(ctx)
	if err != nil {
		return fmt.Errorf("failed to list repair operations: %w", err)
	}

	if len(repairs) > 0 {
		return fmt.Errorf(
			"database has %d unresolved repair operation(s) (first: %s %s, id %s); "+
				"inspect them with 'migraine repair list' and reconcile with 'migraine repair resolve' before applying",
			len(repairs), repairs[0].Direction, repairs[0].Name, repairs[0].ID,
		)
	}

	// Step 3: Decide which direction we are going before changing anything.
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

		return uc.syncChangelogToDatabase(ctx, true)
	}

	// Step 4: Going forward, the files are about to be executed, so this is
	// where the directory has to agree with its changelog. A rollback gets no
	// such check: it legitimately runs with the catalogue of a different
	// version, and its SQL comes from the archive or from the database.
	err = uc.checkIntegrity(ctx)
	if err != nil {
		return err
	}

	// Step 5: Schema initialization and forward baselining happen inside the
	// reconciler's beforeApply hook — after the plan is confirmed and before
	// the first action — so cancelling or having nothing to apply never writes.
	return uc.syncChangelogToDatabase(ctx, false)
}

// checkIntegrity verifies the migration directory against its own changelog and
// reports what it found. It never writes.
//
// Until this replaced it, phase 1 reconciled the directory into changelog.yml:
// a hash that disagreed with its file was rewritten to match the file. That is
// backwards — the recorded hash is the claim being checked, so rewriting it
// destroys the evidence — and it did so in two places at once. In the pod the
// write dies with the Job, but the same binary on a developer's machine wrote
// into the working tree, where the result was committed. It also silently
// undid an h2 hash whenever an older migraine ran, taking the revision's
// transactional block with it.
//
// Filling a hash is fmt's job, and fmt runs in a repository; apply only reads.
//
// The policy is ApplyPolicy, not DefaultPolicy: see its own comment for what
// stops a deploy here and what merely warns.
func (uc *UseCase) checkIntegrity(ctx context.Context) error {
	report, err := integrity.Inspect(uc.opts.migrationDir,
		filepath.Join(uc.opts.migrationDir, uc.opts.changelogFile))
	if err != nil {
		return err
	}

	if report.Render(uc.opts.out, integrity.ApplyPolicy()) {
		uc.opts.logger.ErrorContext(ctx, "Migration directory disagrees with its changelog",
			"dir", uc.opts.migrationDir)

		return errors.New("migration directory integrity check failed")
	}

	return nil
}

// syncChangelogToDatabase syncs changelog to database
func (uc *UseCase) syncChangelogToDatabase(ctx context.Context, rollingBack bool) error {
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

	// Create the tracking/repair schema only once the plan is confirmed.
	reconcilerOpts = append(reconcilerOpts, changelogtodb.WithBeforeApply(func(ctx context.Context) error {
		return uc.prepareDatabase(ctx, rollingBack)
	}))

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

// prepareDatabase runs after plan confirmation and before the first action.
// Baseline only on the way forward: tagging previously untagged rows is how a
// future rollback finds them; doing it while rolling back would rewrite the
// very set being rolled back.
func (uc *UseCase) prepareDatabase(ctx context.Context, rollingBack bool) error {
	err := uc.opts.repo.CreateMigraineRevisionsTable(ctx)
	if err != nil {
		return fmt.Errorf("failed to ensure revisions table exists: %w", err)
	}

	if rollingBack || uc.opts.tag == "" {
		return nil
	}

	count, err := uc.opts.repo.BaselineUntaggedRevisions(ctx, uc.opts.tag)
	if err != nil {
		return fmt.Errorf("failed to baseline untagged revisions: %w", err)
	}

	if count > 0 {
		uc.opts.logger.InfoContext(ctx, "Baseline: tagged untagged revisions",
			"count", count, "tag", uc.opts.tag)
	}

	return nil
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
