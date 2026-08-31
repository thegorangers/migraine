package reconciler_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/reconciler"
)

// helper to build a Migration with name and Up hash.
func migWithHash(name, upHash string) *domains.Migration {
	return &domains.Migration{
		Name: name,
		Hash: &domains.MigrationHash{Up: upHash, Down: ""},
	}
}

// helper to build a Migration with name, Up hash, and Down hash.
//
//nolint:unparam // kept as a parameter so cases read the same as the other helpers
func migWithFullHash(name, upHash, downHash string) *domains.Migration {
	return &domains.Migration{
		Name: name,
		Hash: &domains.MigrationHash{Up: upHash, Down: downHash},
	}
}

// helper to build a Migration with name only (nil hash).
func migNoHash(name string) *domains.Migration {
	return &domains.Migration{
		Name: name,
	}
}

func TestComputeDiff(t *testing.T) {
	t.Parallel()

	t.Run("both nil returns empty diff", func(t *testing.T) {
		t.Parallel()

		result := reconciler.ComputeDiff(nil, nil)

		assert.NotNil(t, result)
		assert.Empty(t, result.Added)
		assert.Empty(t, result.Removed)
		assert.Empty(t, result.Modified)
		assert.False(t, result.HasChanges())
	})

	t.Run("source nil and target has migrations returns all removed", func(t *testing.T) {
		t.Parallel()

		target := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_a", "hash_a"),
				migWithHash("mig_b", "hash_b"),
			},
		}

		result := reconciler.ComputeDiff(nil, target)

		assert.NotNil(t, result)
		assert.Empty(t, result.Added)
		assert.Empty(t, result.Modified)
		assert.Len(t, result.Removed, 2)
		assert.Equal(t, "mig_a", result.Removed[0].Migration.Name)
		assert.Equal(t, "mig_b", result.Removed[1].Migration.Name)
	})

	t.Run("target nil and source has migrations returns all added", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_x", "hash_x"),
				migWithHash("mig_y", "hash_y"),
				migWithHash("mig_z", "hash_z"),
			},
		}

		result := reconciler.ComputeDiff(source, nil)

		assert.NotNil(t, result)
		assert.Empty(t, result.Removed)
		assert.Empty(t, result.Modified)
		assert.Len(t, result.Added, 3)
		assert.Equal(t, "mig_x", result.Added[0].Migration.Name)
		assert.Equal(t, "mig_y", result.Added[1].Migration.Name)
		assert.Equal(t, "mig_z", result.Added[2].Migration.Name)
	})

	t.Run("same migrations with same name and hash returns no diff", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_1", "aaa"),
				migWithHash("mig_2", "bbb"),
			},
		}
		target := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_1", "aaa"),
				migWithHash("mig_2", "bbb"),
			},
		}

		result := reconciler.ComputeDiff(source, target)

		assert.NotNil(t, result)
		assert.Empty(t, result.Added)
		assert.Empty(t, result.Removed)
		assert.Empty(t, result.Modified)
		assert.False(t, result.HasChanges())
	})

	t.Run("same name different hash returns modified", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_1", "new_hash"),
			},
		}
		target := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_1", "old_hash"),
			},
		}

		result := reconciler.ComputeDiff(source, target)

		assert.NotNil(t, result)
		assert.Empty(t, result.Added)
		assert.Empty(t, result.Removed)
		assert.Len(t, result.Modified, 1)

		mod := result.Modified[0]
		assert.Equal(t, "mig_1", mod.Migration.Name)
		assert.Equal(t, "new_hash", mod.NewHash.Up)
		assert.Equal(t, "old_hash", mod.OldHash.Up)
	})

	t.Run("mix of added removed and modified", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("common_unchanged", "same_hash"),
				migWithHash("common_modified", "new_hash"),
				migWithHash("only_in_source", "src_hash"),
			},
		}
		target := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("common_unchanged", "same_hash"),
				migWithHash("common_modified", "old_hash"),
				migWithHash("only_in_target", "tgt_hash"),
			},
		}

		result := reconciler.ComputeDiff(source, target)

		assert.NotNil(t, result)

		// Added: only_in_source
		assert.Len(t, result.Added, 1)
		assert.Equal(t, "only_in_source", result.Added[0].Migration.Name)

		// Removed: only_in_target
		assert.Len(t, result.Removed, 1)
		assert.Equal(t, "only_in_target", result.Removed[0].Migration.Name)

		// Modified: common_modified
		assert.Len(t, result.Modified, 1)
		assert.Equal(t, "common_modified", result.Modified[0].Migration.Name)
		assert.Equal(t, "old_hash", result.Modified[0].OldHash.Up)
		assert.Equal(t, "new_hash", result.Modified[0].NewHash.Up)

		assert.True(t, result.HasChanges())
	})

	t.Run("nil migrations in revisions are skipped", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{
			Revisions: []*domains.Migration{
				nil,
				migWithHash("real_mig", "hash_1"),
				nil,
			},
		}
		target := &domains.Changelog{
			Revisions: []*domains.Migration{
				nil,
				migWithHash("target_mig", "hash_2"),
				nil,
			},
		}

		result := reconciler.ComputeDiff(source, target)

		assert.NotNil(t, result)
		assert.Len(t, result.Added, 1)
		assert.Equal(t, "real_mig", result.Added[0].Migration.Name)
		assert.Len(t, result.Removed, 1)
		assert.Equal(t, "target_mig", result.Removed[0].Migration.Name)
		assert.Empty(t, result.Modified)
	})

	t.Run("order is preserved in results", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("alpha", "h_alpha"),
				migWithHash("beta", "h_beta"),
				migWithHash("gamma", "h_gamma"),
			},
		}
		target := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("delta", "h_delta"),
				migWithHash("epsilon", "h_epsilon"),
			},
		}

		result := reconciler.ComputeDiff(source, target)

		// Added should preserve source order
		assert.Len(t, result.Added, 3)
		assert.Equal(t, "alpha", result.Added[0].Migration.Name)
		assert.Equal(t, "beta", result.Added[1].Migration.Name)
		assert.Equal(t, "gamma", result.Added[2].Migration.Name)

		// Removed should preserve target order
		assert.Len(t, result.Removed, 2)
		assert.Equal(t, "delta", result.Removed[0].Migration.Name)
		assert.Equal(t, "epsilon", result.Removed[1].Migration.Name)
	})

	t.Run("order preserved for modified entries", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("first", "new1"),
				migWithHash("second", "new2"),
				migWithHash("third", "new3"),
			},
		}
		target := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("first", "old1"),
				migWithHash("second", "old2"),
				migWithHash("third", "old3"),
			},
		}

		result := reconciler.ComputeDiff(source, target)

		assert.Empty(t, result.Added)
		assert.Empty(t, result.Removed)
		assert.Len(t, result.Modified, 3)
		assert.Equal(t, "first", result.Modified[0].Migration.Name)
		assert.Equal(t, "second", result.Modified[1].Migration.Name)
		assert.Equal(t, "third", result.Modified[2].Migration.Name)
	})

	t.Run("empty changelogs with no revisions returns no diff", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{Revisions: []*domains.Migration{}}
		target := &domains.Changelog{Revisions: []*domains.Migration{}}

		result := reconciler.ComputeDiff(source, target)

		assert.NotNil(t, result)
		assert.Empty(t, result.Added)
		assert.Empty(t, result.Removed)
		assert.Empty(t, result.Modified)
		assert.False(t, result.HasChanges())
	})

	t.Run("source with nil hash vs target with hash treated as modified", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{
			Revisions: []*domains.Migration{
				migNoHash("mig_1"),
			},
		}
		target := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_1", "some_hash"),
			},
		}

		result := reconciler.ComputeDiff(source, target)

		// IsSame returns false when one hash is nil and the other is not
		assert.Empty(t, result.Added)
		assert.Empty(t, result.Removed)
		assert.Len(t, result.Modified, 1)
		assert.Equal(t, "mig_1", result.Modified[0].Migration.Name)
		assert.Nil(t, result.Modified[0].NewHash)
		assert.NotNil(t, result.Modified[0].OldHash)
	})

	t.Run("both nil hashes treated as same", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{
			Revisions: []*domains.Migration{
				migNoHash("mig_1"),
			},
		}
		target := &domains.Changelog{
			Revisions: []*domains.Migration{
				migNoHash("mig_1"),
			},
		}

		result := reconciler.ComputeDiff(source, target)

		assert.Empty(t, result.Added)
		assert.Empty(t, result.Removed)
		assert.Empty(t, result.Modified)
		assert.False(t, result.HasChanges())
	})

	t.Run("modified entry stores full hash including down", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithFullHash("mig_1", "new_up", "new_down"),
			},
		}
		target := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithFullHash("mig_1", "old_up", "old_down"),
			},
		}

		result := reconciler.ComputeDiff(source, target)

		assert.Len(t, result.Modified, 1)
		mod := result.Modified[0]
		assert.Equal(t, "new_up", mod.NewHash.Up)
		assert.Equal(t, "new_down", mod.NewHash.Down)
		assert.Equal(t, "old_up", mod.OldHash.Up)
		assert.Equal(t, "old_down", mod.OldHash.Down)
	})

	t.Run("IsSame only compares Up hash so different Down hash is not modified", func(t *testing.T) {
		t.Parallel()

		source := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithFullHash("mig_1", "same_up", "different_down_source"),
			},
		}
		target := &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithFullHash("mig_1", "same_up", "different_down_target"),
			},
		}

		result := reconciler.ComputeDiff(source, target)

		// IsSame compares Name and Hash.Up only, so same Up means no modification
		assert.Empty(t, result.Added)
		assert.Empty(t, result.Removed)
		assert.Empty(t, result.Modified)
		assert.False(t, result.HasChanges())
	})
}

func TestDiffResult_HasChanges(t *testing.T) {
	t.Parallel()

	t.Run("nil DiffResult returns false", func(t *testing.T) {
		t.Parallel()

		var result *reconciler.DiffResult

		assert.False(t, result.HasChanges())
	})

	t.Run("empty DiffResult returns false", func(t *testing.T) {
		t.Parallel()

		result := &reconciler.DiffResult{}

		assert.False(t, result.HasChanges())
	})

	t.Run("only Added returns true", func(t *testing.T) {
		t.Parallel()

		result := &reconciler.DiffResult{
			Added: []*reconciler.DiffEntry{
				{Migration: migNoHash("m1")},
			},
		}

		assert.True(t, result.HasChanges())
	})

	t.Run("only Removed returns true", func(t *testing.T) {
		t.Parallel()

		result := &reconciler.DiffResult{
			Removed: []*reconciler.DiffEntry{
				{Migration: migNoHash("m1")},
			},
		}

		assert.True(t, result.HasChanges())
	})

	t.Run("only Modified returns true", func(t *testing.T) {
		t.Parallel()

		result := &reconciler.DiffResult{
			Modified: []*reconciler.DiffEntry{
				{Migration: migNoHash("m1")},
			},
		}

		assert.True(t, result.HasChanges())
	})

	t.Run("all three populated returns true", func(t *testing.T) {
		t.Parallel()

		result := &reconciler.DiffResult{
			Added:    []*reconciler.DiffEntry{{Migration: migNoHash("a")}},
			Removed:  []*reconciler.DiffEntry{{Migration: migNoHash("r")}},
			Modified: []*reconciler.DiffEntry{{Migration: migNoHash("m")}},
		}

		assert.True(t, result.HasChanges())
	})
}

func TestReconcileResult_HasActions(t *testing.T) {
	t.Parallel()

	t.Run("nil ReconcileResult returns false", func(t *testing.T) {
		t.Parallel()

		var result *reconciler.ReconcileResult

		assert.False(t, result.HasActions())
	})

	t.Run("empty actions returns false", func(t *testing.T) {
		t.Parallel()

		result := &reconciler.ReconcileResult{
			Actions: []*reconciler.Action{},
		}

		assert.False(t, result.HasActions())
	})

	t.Run("nil actions slice returns false", func(t *testing.T) {
		t.Parallel()

		result := &reconciler.ReconcileResult{}

		assert.False(t, result.HasActions())
	})

	t.Run("with actions returns true", func(t *testing.T) {
		t.Parallel()

		result := &reconciler.ReconcileResult{
			Actions: []*reconciler.Action{
				reconciler.ActionTypeApplyMigration.CreateAction(migNoHash("m1")),
			},
		}

		assert.True(t, result.HasActions())
	})

	t.Run("with multiple actions returns true", func(t *testing.T) {
		t.Parallel()

		result := &reconciler.ReconcileResult{
			Actions: []*reconciler.Action{
				reconciler.ActionTypeApplyMigration.CreateAction(migNoHash("m1")),
				reconciler.ActionTypeRollbackMigration.CreateAction(migNoHash("m2")),
				reconciler.ActionTypeAddToChangelog.CreateAction(migNoHash("m3")),
			},
		}

		assert.True(t, result.HasActions())
	})
}
