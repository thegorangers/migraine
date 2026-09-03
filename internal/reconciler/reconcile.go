package reconciler

import (
	"context"
	"errors"

	"github.com/thegorangers/migraine/internal/domains"
)

// ErrDatabaseRequired is returned when changelog_to_db connection is required but not provided
var ErrDatabaseRequired = errors.New("changelog_to_db connection required for this operation")

// ReconcileResult contains the result of reconciliation comparison
type ReconcileResult struct {
	Actions []*Action
	DryRun  bool
}

// HasActions returns true if there are actions to perform
func (r *ReconcileResult) HasActions() bool {
	return r != nil && len(r.Actions) > 0
}

// Reconciler compares desired state with actual state and produces actions
type Reconciler interface {
	// Reconcile compares states and returns actions needed to synchronize them
	Reconcile(ctx context.Context) (*ReconcileResult, error)

	// Apply executes all actions from reconciliation result
	Apply(ctx context.Context, result *ReconcileResult) error
}

// StateGetter provides state from a specific source
type StateGetter interface {
	// GetState returns changelog state from this source
	GetState(ctx context.Context) (*domains.Changelog, error)
}

// StateWriter can modify state
type StateWriter interface {
	StateGetter

	// WriteState writes changelog to the source
	WriteState(ctx context.Context, changelog *domains.Changelog) error
}

// TagQueryProvider allows querying migrations by deploy tag
type TagQueryProvider interface {
	GetRevisionsNewerThanTag(ctx context.Context, tag string) ([]*domains.Migration, error)
}

// RollbackPlanner resolves a whole rollback set before any of it is executed.
//
// Implemented by executors that can take a down migration from more than one
// source: resolving up front is what turns "the archive covers only half of
// this" into a refusal instead of a discovery made halfway through.
type RollbackPlanner interface {
	PlanRollback(ctx context.Context, tag string, migrations []*domains.Migration, allowMixedSources bool) error
}

// MigrationExecutor executes migrations against the changelog_to_db
type MigrationExecutor interface {
	// ApplyMigration applies a single migration with an optional deploy tag
	ApplyMigration(ctx context.Context, tag string, migration *domains.Migration) error

	// RollbackMigration rolls back a single migration with an optional deploy tag
	RollbackMigration(ctx context.Context, tag string, migration *domains.Migration) error
}

// DiffResult represents difference between two states
type DiffResult struct {
	Added    []*DiffEntry // Entries in source but not in target
	Removed  []*DiffEntry // Entries in target but not in source
	Modified []*DiffEntry // Entries with different hashes
}

// HasChanges returns true if there are any differences
func (d *DiffResult) HasChanges() bool {
	return d != nil && (len(d.Added) > 0 || len(d.Removed) > 0 || len(d.Modified) > 0)
}

// DiffEntry represents a single difference
type DiffEntry struct {
	Migration *domains.Migration
	OldHash   *domains.MigrationHash // For modified entries
	NewHash   *domains.MigrationHash // For modified entries
}

// ComputeDiff compares source (desired) with target (actual) and returns differences.
// Uses map for O(1) lookups while iterating over ordered slices to preserve migration order.
func ComputeDiff(source, target *domains.Changelog) *DiffResult {
	result := &DiffResult{Added: nil, Removed: nil, Modified: nil}

	if source == nil && target == nil {
		return result
	}

	sourceMap := buildMigrationMap(source)
	targetMap := buildMigrationMap(target)

	if source != nil {
		for _, srcMig := range source.Revisions {
			if srcMig == nil {
				continue
			}

			targetMig := targetMap[srcMig.Name]
			if targetMig == nil {
				result.Added = append(result.Added, &DiffEntry{
					Migration: srcMig,
					OldHash:   nil,
					NewHash:   nil,
				})
			} else if !srcMig.IsSame(targetMig) {
				result.Modified = append(result.Modified, &DiffEntry{
					Migration: srcMig,
					OldHash:   targetMig.Hash,
					NewHash:   srcMig.Hash,
				})
			}
		}
	}

	if target != nil {
		for _, tgtMig := range target.Revisions {
			if tgtMig == nil {
				continue
			}

			if _, exists := sourceMap[tgtMig.Name]; !exists {
				result.Removed = append(result.Removed, &DiffEntry{
					Migration: tgtMig,
					OldHash:   nil,
					NewHash:   nil,
				})
			}
		}
	}

	return result
}

// buildMigrationMap creates a flat map for O(1) migration lookup by name
func buildMigrationMap(changelog *domains.Changelog) map[string]*domains.Migration {
	migMap := make(map[string]*domains.Migration)
	if changelog == nil {
		return migMap
	}

	for _, mig := range changelog.Revisions {
		if mig != nil {
			migMap[mig.Name] = mig
		}
	}

	return migMap
}
