package localtochangelog

import (
	"context"
	"fmt"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/reconciler"
)

// Reconciler syncs local_to_changelog files to changelog.yml
// Local files are the source, changelog is the target
type Reconciler struct {
	opts options
}

// NewReconciler creates a new reconciler for local_to_changelog -> changelog sync
func NewReconciler(opts ...Option) *Reconciler {
	o := defaultOptions()
	for _, opt := range opts {
		opt.apply(&o)
	}

	return &Reconciler{
		opts: o,
	}
}

// Reconcile compares local_to_changelog files with changelog and returns actions to sync
func (r *Reconciler) Reconcile(ctx context.Context) (*reconciler.ReconcileResult, error) {
	localState, err := r.opts.getter.GetState(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get local_to_changelog state: %w", err)
	}

	changelogState, err := r.opts.writer.GetState(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get changelog state: %w", err)
	}

	diff := reconciler.ComputeDiff(localState, changelogState)

	result := &reconciler.ReconcileResult{Actions: make([]*reconciler.Action, 0), DryRun: false}

	for _, entry := range diff.Added {
		result.Actions = append(result.Actions, reconciler.ActionTypeAddToChangelog.CreateAction(entry.Tag, entry.Migration))
	}

	for _, entry := range diff.Modified {
		result.Actions = append(result.Actions, reconciler.ActionTypeUpdateChangelog.CreateAction(entry.Tag, entry.Migration))
	}

	return result, nil
}

// Apply executes all actions - updates changelog.yml with local_to_changelog file state
func (r *Reconciler) Apply(ctx context.Context, result *reconciler.ReconcileResult) error {
	if !result.HasActions() {
		r.opts.logger.InfoContext(ctx, "No changes to apply to changelog")

		return nil
	}

	changelogState, err := r.opts.writer.GetState(ctx)
	if err != nil {
		return fmt.Errorf("failed to get changelog state: %w", err)
	}

	if changelogState == nil {
		changelogState = &domains.Changelog{}
	}

	// Apply each action
	for _, action := range result.Actions {
		switch action.Type {
		case reconciler.ActionTypeAddToChangelog:
			r.opts.logger.InfoContext(ctx, "Adding migration to changelog", "tag", action.Tag, "name", action.Migration.Name)

			changelogState.Revisions = changelogState.Revisions.Add(action.Tag, action.Migration)
		case reconciler.ActionTypeUpdateChangelog:
			r.opts.logger.InfoContext(ctx, "Updating migration hash in changelog", "tag", action.Tag, "name", action.Migration.Name)

		LOOP:
			for _, rev := range changelogState.Revisions {
				if rev.Tag != action.Tag {
					continue
				}

				for _, mig := range rev.Migrations {
					if mig.Name == action.Migration.Name {
						changelogState.Revisions = changelogState.Revisions.Add(action.Tag, action.Migration)

						break LOOP
					}
				}
			}
		case reconciler.ActionTypeApplyMigration, reconciler.ActionTypeRollbackMigration:
			r.opts.logger.Warn("Unexpected action type for changelog reconciler", "type", action.Type)
		}
	}

	if _err := r.opts.writer.WriteState(ctx, changelogState); _err != nil {
		return fmt.Errorf("failed to write changelog: %w", _err)
	}

	r.opts.logger.InfoContext(ctx, "Changelog updated successfully", "actions_applied", len(result.Actions))

	return nil
}
