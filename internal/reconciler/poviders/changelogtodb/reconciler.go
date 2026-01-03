package changelogtodb

import (
	"context"
	"fmt"
	"os"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/reconciler"
)

// Reconciler syncs changelog to changelog_to_db
// Changelog is the source (desired), changelog_to_db is the target (actual)
type Reconciler struct {
	opts options
}

type PromptFunc[T comparable] func(ctx context.Context) T

// NewReconciler creates a new reconciler for changelog -> changelog_to_db sync
func NewReconciler(opts ...Option) *Reconciler {
	o := defaultOptions()
	for _, opt := range opts {
		opt.apply(&o)
	}

	return &Reconciler{
		opts: o,
	}
}

// Reconcile compares changelog with changelog_to_db and returns actions to sync
func (r *Reconciler) Reconcile(ctx context.Context) (*reconciler.ReconcileResult, error) {
	changelogState, err := r.opts.changelog.GetState(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get changelog state: %w", err)
	}

	databaseState, err := r.opts.database.GetState(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get changelog_to_db state: %w", err)
	}

	result := &reconciler.ReconcileResult{Actions: make([]*reconciler.Action, 0), DryRun: true}

	targetIndex := len(changelogState.Revisions) - 1
	if r.opts.targetVersion != "" {
		targetIndex = changelogState.FindVersionIndex(r.opts.targetVersion)
		if targetIndex < 0 {
			return nil, fmt.Errorf("target version %s not found in changelog", r.opts.targetVersion)
		}
	}

	currentVersion := databaseState.GetCurrentVersion()
	currentIndex := -1

	if currentVersion != "" {
		currentIndex = changelogState.FindVersionIndex(currentVersion)
	}

	if r.opts.targetVersion != "" {
		r.opts.logger.InfoContext(ctx, "Version comparison",
			"current", currentVersion,
			"target", r.opts.targetVersion,
			"comparison", targetIndex-currentIndex,
		)
	}

	params := reconcileParams{
		changelogState: changelogState,
		databaseState:  databaseState,
		targetIndex:    targetIndex,
	}

	if targetIndex > currentIndex {
		if r.opts.targetVersion != "" {
			r.opts.logger.InfoContext(ctx, "Applying migrations up to target version")
		}

		return r.applyToVersion(ctx, params)
	} else if targetIndex < currentIndex {
		r.opts.logger.InfoContext(ctx, "Rolling back to target version")

		return r.rollbackToVersion(ctx, params)
	}

	if r.opts.targetVersion != "" {
		r.opts.logger.InfoContext(ctx, "Database is already at target version")
	} else {
		r.opts.logger.InfoContext(ctx, "Database is up to date")
	}

	return result, nil
}

// reconcileParams holds parameters for reconciliation operations
type reconcileParams struct {
	changelogState *domains.Changelog
	databaseState  *domains.Changelog
	targetIndex    int
}

// applyToVersion creates actions to apply migrations up to target version index
func (r *Reconciler) applyToVersion(ctx context.Context, params reconcileParams) (*reconciler.ReconcileResult, error) {
	filteredChangelog := params.changelogState.FilterUpToIndex(params.targetIndex)

	diff := reconciler.ComputeDiff(filteredChangelog, params.databaseState)

	result := &reconciler.ReconcileResult{Actions: make([]*reconciler.Action, 0), DryRun: true}

	for _, entry := range diff.Added {
		result.Actions = append(result.Actions, &reconciler.Action{
			Type:      reconciler.ActionTypeApplyMigration,
			Tag:       entry.Tag,
			Migration: entry.Migration,
		})
	}

	if r.opts.targetVersion == "" {
		for _, entry := range diff.Modified {
			r.opts.logger.WarnContext(ctx, "Migration hash mismatch detected",
				"tag", entry.Tag,
				"name", entry.Migration.Name,
				"warning", "Migration was modified after being applied to changelog_to_db",
			)
		}

		for _, entry := range diff.Removed {
			r.opts.logger.WarnContext(
				ctx,
				"Migration exists in database but not in changelog",
				"tag", entry.Tag,
				"name", entry.Migration.Name,
			)
		}
	}

	return result, nil
}

// rollbackToVersion creates actions to rollback migrations to target version
func (r *Reconciler) rollbackToVersion(
	_ context.Context,
	params reconcileParams,
) (*reconciler.ReconcileResult, error) {
	filteredChangelog := params.changelogState.FilterUpToIndex(params.targetIndex)
	diff := reconciler.ComputeDiff(filteredChangelog, params.databaseState)

	result := &reconciler.ReconcileResult{Actions: make([]*reconciler.Action, 0), DryRun: true}

	for i := len(diff.Removed) - 1; i >= 0; i-- {
		entry := diff.Removed[i]
		result.Actions = append(result.Actions, &reconciler.Action{
			Type:      reconciler.ActionTypeRollbackMigration,
			Tag:       entry.Tag,
			Migration: entry.Migration,
		})
	}

	return result, nil
}

// Rollback creates actions to rollback all migrations
func (r *Reconciler) Rollback(ctx context.Context, databaseState *domains.Changelog) (
	*reconciler.ReconcileResult, error,
) {
	result := &reconciler.ReconcileResult{Actions: make([]*reconciler.Action, 0), DryRun: true}

	if databaseState == nil || len(databaseState.Revisions) == 0 {
		r.opts.logger.InfoContext(ctx, "No migrations to rollback")

		return result, nil
	}

	for i := len(databaseState.Revisions) - 1; i >= 0; i-- {
		rev := databaseState.Revisions[i]
		if rev == nil {
			continue
		}

		for j := len(rev.Migrations) - 1; j >= 0; j-- {
			result.Actions = append(result.Actions, &reconciler.Action{
				Type:      reconciler.ActionTypeRollbackMigration,
				Tag:       rev.Tag,
				Migration: rev.Migrations[j],
			})
		}
	}

	return result, nil
}

// Apply executes all actions - applies or rolls back migrations
func (r *Reconciler) Apply(ctx context.Context, result *reconciler.ReconcileResult) error {
	if !result.HasActions() {
		r.opts.logger.InfoContext(ctx, "Database is up to date, no migrations to apply")

		return nil
	}

	if r.opts.confirmFunc != nil {
		r.printPlan(result)

		if !r.opts.confirmFunc(ctx) {
			r.opts.logger.InfoContext(ctx, "Migration cancelled by user")

			return nil
		}
	}

	// Use database StateProvider as executor if no explicit executor provided
	executor := r.opts.executor
	if executor == nil {
		// database already implements MigrationExecutor interface
		if dbExecutor, ok := r.opts.database.(reconciler.MigrationExecutor); ok {
			executor = dbExecutor
		} else {
			return fmt.Errorf("no migration executor available")
		}
	}

	for _, action := range result.Actions {
		switch action.Type {
		case reconciler.ActionTypeApplyMigration:
			if err := executor.ApplyMigration(ctx, action.Tag, action.Migration); err != nil {
				return fmt.Errorf("failed to apply migration %s/%s: %w", action.Tag, action.Migration.Name, err)
			}

		case reconciler.ActionTypeRollbackMigration:
			if err := executor.RollbackMigration(ctx, action.Tag, action.Migration); err != nil {
				return fmt.Errorf("failed to rollback migration %s/%s: %w", action.Tag, action.Migration.Name, err)
			}

		case reconciler.ActionTypeAddToChangelog, reconciler.ActionTypeUpdateChangelog:
			r.opts.logger.Warn("Unexpected action type for changelog_to_db reconciler", "type", action.Type)
		}
	}

	r.opts.logger.InfoContext(ctx, "All migrations executed successfully", "count", len(result.Actions))

	return nil
}

// printPlan displays the migration plan to the user
func (r *Reconciler) printPlan(result *reconciler.ReconcileResult) {
	w := r.opts.outputWriter
	if w == nil {
		w = os.Stdout
	}

	_, _ = fmt.Fprintln(w, "")
	_, _ = fmt.Fprintln(w, "Migration Plan")
	_, _ = fmt.Fprintln(w, "==============")
	_, _ = fmt.Fprintln(w, "")

	if !result.HasActions() {
		_, _ = fmt.Fprintln(w, "  (no changes)")

		return
	}

	for _, action := range result.Actions {
		_, _ = fmt.Fprintf(w, "  %s\n", action.String())
	}

	_, _ = fmt.Fprintln(w, "")
	_, _ = fmt.Fprintf(w, "Total: %d migration(s) to apply\n", len(result.Actions))
	_, _ = fmt.Fprintln(w, "")
}
