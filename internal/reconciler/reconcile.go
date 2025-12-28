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

// MigrationExecutor executes migrations against the changelog_to_db
type MigrationExecutor interface {
	// ApplyMigration applies a single migration
	ApplyMigration(ctx context.Context, tag string, migration *domains.Migration) error

	// RollbackMigration rolls back a single migration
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
	Tag       string
	Migration *domains.Migration
	OldHash   *domains.MigrationHash // For modified entries
	NewHash   *domains.MigrationHash // For modified entries
}

// ComputeDiff compares source (desired) with target (actual) and returns differences.
// Uses map for O(1) lookups while iterating over ordered slices to preserve migration order.
func ComputeDiff(source, target *domains.Changelog) *DiffResult {
	result := &DiffResult{}

	if source == nil && target == nil {
		return result
	}

	sourceMap := buildMigrationMap(source)
	targetMap := buildMigrationMap(target)

	if source != nil {
		for _, rev := range source.Revisions {
			for _, srcMig := range rev.Migrations {
				targetMig := lookupMigration(targetMap, rev.Tag, srcMig.Name)
				if targetMig == nil {
					result.Added = append(result.Added, &DiffEntry{
						Tag:       rev.Tag,
						Migration: srcMig,
					})
				} else if !srcMig.IsSame(targetMig) {
					result.Modified = append(result.Modified, &DiffEntry{
						Tag:       rev.Tag,
						Migration: srcMig,
						OldHash:   targetMig.Hash,
						NewHash:   srcMig.Hash,
					})
				}
			}
		}
	}

	if target != nil {
		for _, rev := range target.Revisions {
			for _, tgtMig := range rev.Migrations {
				if sourceMig := lookupMigration(sourceMap, rev.Tag, tgtMig.Name); sourceMig == nil {
					result.Removed = append(result.Removed, &DiffEntry{
						Tag:       rev.Tag,
						Migration: tgtMig,
					})
				}
			}
		}
	}

	return result
}

// buildMigrationMap creates a nested map for O(1) migration lookup by tag and name
func buildMigrationMap(changelog *domains.Changelog) map[string]map[string]*domains.Migration {
	migMap := make(map[string]map[string]*domains.Migration)
	if changelog == nil {
		return migMap
	}

	for _, rev := range changelog.Revisions {
		if rev == nil {
			continue
		}

		if migMap[rev.Tag] == nil {
			migMap[rev.Tag] = make(map[string]*domains.Migration)
		}

		for _, mig := range rev.Migrations {
			if mig != nil {
				migMap[rev.Tag][mig.Name] = mig
			}
		}
	}

	return migMap
}

// lookupMigration retrieves a migration from the map, returning nil if not found
func lookupMigration(migMap map[string]map[string]*domains.Migration, tag, name string) *domains.Migration {
	if tagMap, exists := migMap[tag]; exists {
		return tagMap[name]
	}

	return nil
}
