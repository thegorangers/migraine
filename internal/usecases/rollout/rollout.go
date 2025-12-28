package rollout

import (
	"context"
	"errors"

	"github.com/thegorangers/migraine/internal/reconciler/poviders/changelogtodb"
	"github.com/thegorangers/migraine/internal/reconciler/states/database"
)

// UseCase handles rollback/undo of all migrations (k8s-style rollout undo).
type UseCase struct {
	opts options
}

// New creates a new rollout use case.
func New(opts ...Option) *UseCase {
	o := defaultOptions()
	for _, opt := range opts {
		opt.apply(&o)
	}

	return &UseCase{
		opts: o,
	}
}

// Execute performs the rollback of all migrations from the database.
// Returns error if rollback fails.
func (uc *UseCase) Execute(ctx context.Context) error {
	if uc.opts.repo == nil {
		uc.opts.logger.Error("Database connection required for rollout undo")

		return errors.New("database connection required")
	}

	uc.opts.logger.InfoContext(ctx, "Rolling back all migrations (rollout undo)")

	// Create database state provider
	dbProvider := database.NewStateProvider(
		uc.opts.repo,
		uc.opts.migrationDir,
		uc.opts.logger,
		database.WithLogger(uc.opts.logger),
	)

	// Get current database state
	databaseState, err := dbProvider.GetState(ctx)
	if err != nil {
		return err
	}

	// Check if there are any migrations to rollback
	if databaseState == nil || len(databaseState.Revisions) == 0 {
		uc.opts.logger.InfoContext(ctx, "No migrations to rollback - database is clean")

		return nil
	}

	// Build reconciler options
	// Note: dbProvider now implements both StateWriter and MigrationExecutor
	reconcilerOpts := []changelogtodb.Option{
		changelogtodb.WithDatabase(dbProvider),
		changelogtodb.WithMigrationDir(uc.opts.migrationDir),
		changelogtodb.WithLogger(uc.opts.logger),
	}

	// Set confirmation function
	if uc.opts.confirmFunc != nil {
		reconcilerOpts = append(reconcilerOpts, changelogtodb.WithPromptFunc(uc.opts.confirmFunc))
	} else {
		reconcilerOpts = append(reconcilerOpts, changelogtodb.WithPromptFunc(func(_ context.Context) bool { return true }))
	}

	changelogReconciler := changelogtodb.NewReconciler(reconcilerOpts...)

	// Get rollback actions
	result, err := changelogReconciler.Rollback(ctx, databaseState)
	if err != nil {
		return err
	}

	if !result.HasActions() {
		uc.opts.logger.InfoContext(ctx, "No migrations to rollback")

		return nil
	}

	// Apply rollback
	return changelogReconciler.Apply(ctx, result)
}
