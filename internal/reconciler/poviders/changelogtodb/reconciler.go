package changelogtodb

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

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

	if r.opts.tag != "" {
		return r.reconcileWithTag(ctx, changelogState, databaseState)
	}

	return r.applyPending(ctx, changelogState, databaseState)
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

	for _, v := range slices.Backward(databaseState.Revisions) {
		mig := v
		if mig == nil {
			continue
		}

		result.Actions = append(result.Actions, &reconciler.Action{
			Type:      reconciler.ActionTypeRollbackMigration,
			Tag:       r.opts.tag,
			Migration: mig,
		})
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
			return errors.New("no migration executor available")
		}
	}

	// Resolve every down migration before running any of them, so a partly
	// covered archive is refused with nothing executed.
	if planner, ok := executor.(reconciler.RollbackPlanner); ok {
		var (
			rollbacks []*domains.Migration
			tag       string
		)

		for _, action := range result.Actions {
			if action.Type == reconciler.ActionTypeRollbackMigration {
				rollbacks = append(rollbacks, action.Migration)
				tag = action.Tag
			}
		}

		if len(rollbacks) > 0 {
			err := planner.PlanRollback(ctx, tag, rollbacks, r.opts.allowMixedRollbackSources)
			if err != nil {
				return err
			}
		}
	}

	// Schema initialization runs only after the whole rollback set has been
	// resolved, so a failed preflight leaves the database untouched.
	err := r.runBeforeApply(ctx)
	if err != nil {
		return err
	}

	for _, action := range result.Actions {
		switch action.Type {
		case reconciler.ActionTypeApplyMigration:
			err := executor.ApplyMigration(ctx, action.Tag, action.Migration)
			if err != nil {
				return fmt.Errorf("failed to apply migration %s: %w", action.Migration.Name, err)
			}

		case reconciler.ActionTypeRollbackMigration:
			err := executor.RollbackMigration(ctx, action.Tag, action.Migration)
			if err != nil {
				return fmt.Errorf("failed to rollback migration %s: %w", action.Migration.Name, err)
			}

		case reconciler.ActionTypeAddToChangelog, reconciler.ActionTypeUpdateChangelog:
			r.opts.logger.Warn("Unexpected action type for changelog_to_db reconciler", "type", action.Type)
		}
	}

	r.opts.logger.InfoContext(ctx, "All migrations executed successfully", "count", len(result.Actions))

	return nil
}

func (r *Reconciler) runBeforeApply(ctx context.Context) error {
	if r.opts.beforeApply == nil {
		return nil
	}

	err := r.opts.beforeApply(ctx)
	if err != nil {
		return fmt.Errorf("before apply hook: %w", err)
	}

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

func (r *Reconciler) reconcileWithTag(
	ctx context.Context,
	changelogState, databaseState *domains.Changelog,
) (*reconciler.ReconcileResult, error) {
	// Check if database supports tag queries
	tagProvider, ok := r.opts.database.(reconciler.TagQueryProvider)
	if !ok {
		// Fall back to regular apply with tag stamping
		return r.applyPending(ctx, changelogState, databaseState)
	}

	// Check for migrations newer than target tag
	newerMigrations, err := tagProvider.GetRevisionsNewerThanTag(ctx, r.opts.tag)
	if err != nil {
		return nil, fmt.Errorf("failed to get revisions newer than tag %s: %w", r.opts.tag, err)
	}

	if len(newerMigrations) > 0 {
		// Rollback mode: there are migrations applied after the target tag
		r.opts.logger.InfoContext(ctx, "Rolling back migrations newer than target tag",
			"tag", r.opts.tag, "count", len(newerMigrations))

		result := &reconciler.ReconcileResult{Actions: make([]*reconciler.Action, 0), DryRun: true}

		// Build changelog map for TxConfig lookup
		changelogMap := make(map[string]*domains.Migration)

		for _, m := range changelogState.Revisions {
			if m != nil {
				changelogMap[m.Name] = m
			}
		}

		// newerMigrations is already in reverse chronological order (newest first)
		for _, m := range newerMigrations {
			// Enrich with TxConfig from changelog if available
			if clMig, exists := changelogMap[m.Name]; exists {
				m.Transactional = clMig.Transactional
			}

			result.Actions = append(result.Actions, &reconciler.Action{
				Type:      reconciler.ActionTypeRollbackMigration,
				Tag:       r.opts.tag,
				Migration: m,
			})
		}

		return result, nil
	}

	// Forward mode: apply pending migrations with tag
	return r.applyPending(ctx, changelogState, databaseState)
}

// applyPending creates actions to apply pending migrations
func (r *Reconciler) applyPending(
	ctx context.Context,
	changelogState, databaseState *domains.Changelog,
) (*reconciler.ReconcileResult, error) {
	diff := reconciler.ComputeDiff(changelogState, databaseState)

	result := &reconciler.ReconcileResult{Actions: make([]*reconciler.Action, 0), DryRun: true}

	for _, entry := range diff.Added {
		result.Actions = append(result.Actions, &reconciler.Action{
			Type:      reconciler.ActionTypeApplyMigration,
			Tag:       r.opts.tag,
			Migration: entry.Migration,
		})
	}

	for _, entry := range diff.Modified {
		r.opts.logger.WarnContext(ctx, "Migration hash mismatch detected",
			"name", entry.Migration.Name,
			"warning", "Migration was modified after being applied to changelog_to_db",
		)
	}

	for _, entry := range diff.Removed {
		r.opts.logger.WarnContext(
			ctx,
			"Migration exists in database but not in changelog",
			"name", entry.Migration.Name,
		)
	}

	if !result.HasActions() {
		r.opts.logger.InfoContext(ctx, "Database is up to date")
	}

	return result, nil
}
