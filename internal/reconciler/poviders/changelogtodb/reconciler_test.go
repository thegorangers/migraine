package changelogtodb_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/reconciler"
	"github.com/thegorangers/migraine/internal/reconciler/poviders/changelogtodb"
)

// ---------------------------------------------------------------------------
// Mock types
// ---------------------------------------------------------------------------

type mockStateGetter struct {
	state *domains.Changelog
	err   error
}

func (m *mockStateGetter) GetState(_ context.Context) (*domains.Changelog, error) {
	return m.state, m.err
}

type mockStateWriter struct {
	mockStateGetter

	written  *domains.Changelog
	writeErr error
}

func (m *mockStateWriter) WriteState(_ context.Context, cl *domains.Changelog) error {
	m.written = cl

	return m.writeErr
}

// mockDBWithTagQuery implements StateWriter and TagQueryProvider.
type mockDBWithTagQuery struct {
	mockStateWriter

	newerMigrations []*domains.Migration
	newerErr        error
}

func (m *mockDBWithTagQuery) GetRevisionsNewerThanTag(
	_ context.Context, _ string,
) ([]*domains.Migration, error) {
	return m.newerMigrations, m.newerErr
}

// mockDBWithExecutor implements StateWriter and MigrationExecutor.
type mockDBWithExecutor struct {
	mockStateWriter

	appliedMigrations []appliedMig
	rolledBack        []appliedMig
	applyErr          error
	rollbackErr       error
}

func (m *mockDBWithExecutor) ApplyMigration(
	_ context.Context, tag string, mig *domains.Migration,
) error {
	m.appliedMigrations = append(m.appliedMigrations, appliedMig{tag: tag, name: mig.Name})

	return m.applyErr
}

func (m *mockDBWithExecutor) RollbackMigration(
	_ context.Context, tag string, mig *domains.Migration,
) error {
	m.rolledBack = append(m.rolledBack, appliedMig{tag: tag, name: mig.Name})

	return m.rollbackErr
}

// mockDBWithTagQueryAndExecutor implements StateWriter, TagQueryProvider, and MigrationExecutor.
type mockExecutor struct {
	appliedMigrations []appliedMig
	rolledBack        []appliedMig
	applyErr          error
	rollbackErr       error
}

type appliedMig struct {
	tag  string
	name string
}

func (m *mockExecutor) ApplyMigration(
	_ context.Context, tag string, mig *domains.Migration,
) error {
	m.appliedMigrations = append(m.appliedMigrations, appliedMig{tag: tag, name: mig.Name})

	return m.applyErr
}

func (m *mockExecutor) RollbackMigration(
	_ context.Context, tag string, mig *domains.Migration,
) error {
	m.rolledBack = append(m.rolledBack, appliedMig{tag: tag, name: mig.Name})

	return m.rollbackErr
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func discardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func mig(name string) *domains.Migration {
	return &domains.Migration{Name: name}
}

func migWithHash(name, upHash, downHash string) *domains.Migration {
	return &domains.Migration{
		Name: name,
		Hash: &domains.MigrationHash{Up: upHash, Down: downHash},
	}
}

func migWithTx(name string, txUp, txDown bool) *domains.Migration {
	return &domains.Migration{
		Name:          name,
		Transactional: &domains.TxConfig{Up: txUp, Down: txDown},
	}
}

// confirmAlways returns a PromptFunc that always returns the given value.
func confirmAlways(val bool) changelogtodb.PromptFunc[bool] {
	return func(_ context.Context) bool { return val }
}

// ---------------------------------------------------------------------------
// Reconcile tests
// ---------------------------------------------------------------------------

func TestReconcile_ForwardApplyWithoutTag(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_1", "h1:aaa", "h1:bbb"),
				migWithHash("mig_2", "h1:ccc", "h1:ddd"),
				migWithHash("mig_3", "h1:eee", "h1:fff"),
			},
		},
	}

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{
				Revisions: []*domains.Migration{
					migWithHash("mig_1", "h1:aaa", "h1:bbb"),
				},
			},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	require.Len(t, result.Actions, 2)
	assert.Equal(t, reconciler.ActionTypeApplyMigration, result.Actions[0].Type)
	assert.Equal(t, "mig_2", result.Actions[0].Migration.Name)
	assert.Empty(t, result.Actions[0].Tag)
	assert.Equal(t, reconciler.ActionTypeApplyMigration, result.Actions[1].Type)
	assert.Equal(t, "mig_3", result.Actions[1].Migration.Name)
	assert.Empty(t, result.Actions[1].Tag)
}

func TestReconcile_ForwardApplyWithTag(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_1", "h1:aaa", "h1:bbb"),
				migWithHash("mig_2", "h1:ccc", "h1:ddd"),
				migWithHash("mig_3", "h1:eee", "h1:fff"),
			},
		},
	}

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{
				Revisions: []*domains.Migration{
					migWithHash("mig_1", "h1:aaa", "h1:bbb"),
				},
			},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithTag("v1.0.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	require.Len(t, result.Actions, 2)

	for _, action := range result.Actions {
		assert.Equal(t, reconciler.ActionTypeApplyMigration, action.Type)
		assert.Equal(t, "v1.0.0", action.Tag)
	}

	assert.Equal(t, "mig_2", result.Actions[0].Migration.Name)
	assert.Equal(t, "mig_3", result.Actions[1].Migration.Name)
}

func TestReconcile_DatabaseUpToDate(t *testing.T) {
	t.Parallel()

	same := []*domains.Migration{
		migWithHash("mig_1", "h1:aaa", "h1:bbb"),
		migWithHash("mig_2", "h1:ccc", "h1:ddd"),
	}

	changelog := &mockStateGetter{
		state: &domains.Changelog{Revisions: same},
	}

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{Revisions: same},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	assert.False(t, result.HasActions(), "expected no actions when database is up to date")
}

func TestReconcile_TagBasedRollback(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				mig("mig_1"),
				mig("mig_2"),
				mig("mig_3"),
			},
		},
	}

	// DB has migrations newer than target tag (e.g. v1.0.0),
	// returned in reverse chronological order.
	database := &mockDBWithTagQuery{
		mockStateWriter: mockStateWriter{
			mockStateGetter: mockStateGetter{
				state: &domains.Changelog{
					Revisions: []*domains.Migration{
						mig("mig_1"),
						mig("mig_2"),
						mig("mig_3"),
					},
				},
			},
		},
		newerMigrations: []*domains.Migration{
			mig("mig_3"),
			mig("mig_2"),
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithTag("v1.0.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	require.Len(t, result.Actions, 2)

	// Rollback actions should be in reverse order (newest first)
	assert.Equal(t, reconciler.ActionTypeRollbackMigration, result.Actions[0].Type)
	assert.Equal(t, "mig_3", result.Actions[0].Migration.Name)
	assert.Equal(t, "v1.0.0", result.Actions[0].Tag)

	assert.Equal(t, reconciler.ActionTypeRollbackMigration, result.Actions[1].Type)
	assert.Equal(t, "mig_2", result.Actions[1].Migration.Name)
	assert.Equal(t, "v1.0.0", result.Actions[1].Tag)
}

func TestReconcile_TagRollbackEnrichesTxConfig(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				mig("mig_1"),
				migWithTx("mig_2", true, false),
				migWithTx("mig_3", false, true),
			},
		},
	}

	database := &mockDBWithTagQuery{
		mockStateWriter: mockStateWriter{
			mockStateGetter: mockStateGetter{
				state: &domains.Changelog{
					Revisions: []*domains.Migration{
						mig("mig_1"),
						mig("mig_2"),
						mig("mig_3"),
					},
				},
			},
		},
		newerMigrations: []*domains.Migration{
			mig("mig_3"),
			mig("mig_2"),
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithTag("v1.0.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	require.Len(t, result.Actions, 2)

	// mig_3 should get TxConfig from changelog: Up=false, Down=true
	require.NotNil(t, result.Actions[0].Migration.Transactional)
	assert.False(t, result.Actions[0].Migration.Transactional.Up)
	assert.True(t, result.Actions[0].Migration.Transactional.Down)

	// mig_2 should get TxConfig from changelog: Up=true, Down=false
	require.NotNil(t, result.Actions[1].Migration.Transactional)
	assert.True(t, result.Actions[1].Migration.Transactional.Up)
	assert.False(t, result.Actions[1].Migration.Transactional.Down)
}

func TestReconcile_TagWithNoNewerMigrations(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_1", "h1:aaa", "h1:bbb"),
				migWithHash("mig_2", "h1:ccc", "h1:ddd"),
			},
		},
	}

	database := &mockDBWithTagQuery{
		mockStateWriter: mockStateWriter{
			mockStateGetter: mockStateGetter{
				state: &domains.Changelog{
					Revisions: []*domains.Migration{
						migWithHash("mig_1", "h1:aaa", "h1:bbb"),
					},
				},
			},
		},
		newerMigrations: []*domains.Migration{}, // No newer migrations
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithTag("v1.0.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	// Should fall through to forward apply
	require.Len(t, result.Actions, 1)
	assert.Equal(t, reconciler.ActionTypeApplyMigration, result.Actions[0].Type)
	assert.Equal(t, "mig_2", result.Actions[0].Migration.Name)
	assert.Equal(t, "v1.0.0", result.Actions[0].Tag)
}

func TestReconcile_DatabaseDoesNotSupportTagQueryProvider(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_1", "h1:aaa", "h1:bbb"),
				migWithHash("mig_2", "h1:ccc", "h1:ddd"),
			},
		},
	}

	// Plain mockStateWriter does NOT implement TagQueryProvider.
	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{
				Revisions: []*domains.Migration{
					migWithHash("mig_1", "h1:aaa", "h1:bbb"),
				},
			},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithTag("v1.0.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	// Falls back to applyPending
	require.Len(t, result.Actions, 1)
	assert.Equal(t, reconciler.ActionTypeApplyMigration, result.Actions[0].Type)
	assert.Equal(t, "mig_2", result.Actions[0].Migration.Name)
	assert.Equal(t, "v1.0.0", result.Actions[0].Tag)
}

func TestReconcile_ErrorGettingChangelogState(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		err: errors.New("changelog read failed"),
	}

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithLogger(discardLogger()),
	)

	_, err := rec.Reconcile(t.Context())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to get changelog state")
}

func TestReconcile_ErrorGettingDatabaseState(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{},
	}

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			err: errors.New("database connection failed"),
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithLogger(discardLogger()),
	)

	_, err := rec.Reconcile(t.Context())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to get changelog_to_db state")
}

func TestReconcile_ErrorGettingNewerRevisions(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{mig("mig_1")},
		},
	}

	database := &mockDBWithTagQuery{
		mockStateWriter: mockStateWriter{
			mockStateGetter: mockStateGetter{
				state: &domains.Changelog{
					Revisions: []*domains.Migration{mig("mig_1")},
				},
			},
		},
		newerErr: errors.New("tag query failed"),
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithTag("v1.0.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	_, err := rec.Reconcile(t.Context())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to get revisions newer than tag v1.0.0")
}

func TestReconcile_ModifiedMigrationsLogWarning(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_1", "h1:new_hash", "h1:bbb"),
			},
		},
	}

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{
				Revisions: []*domains.Migration{
					migWithHash("mig_1", "h1:old_hash", "h1:bbb"),
				},
			},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	assert.False(t, result.HasActions(), "modified migrations should not generate actions")
}

func TestReconcile_RemovedFromChangelogLogWarning(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("mig_1", "h1:aaa", "h1:bbb"),
			},
		},
	}

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{
				Revisions: []*domains.Migration{
					migWithHash("mig_1", "h1:aaa", "h1:bbb"),
					migWithHash("mig_2", "h1:ccc", "h1:ddd"),
				},
			},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	assert.False(t, result.HasActions(), "removed migrations should not generate actions")
}

// ---------------------------------------------------------------------------
// Apply tests
// ---------------------------------------------------------------------------

func TestApply_NoActions(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{Actions: []*reconciler.Action{}, DryRun: true}
	err := rec.Apply(t.Context(), result)

	require.NoError(t, err)
	assert.Empty(t, executor.appliedMigrations)
	assert.Empty(t, executor.rolledBack)
}

func TestApply_ExecutesApplyActions(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "v1.0.0", Migration: mig("mig_1")},
			{Type: reconciler.ActionTypeApplyMigration, Tag: "v1.0.0", Migration: mig("mig_2")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)

	require.NoError(t, err)
	require.Len(t, executor.appliedMigrations, 2)
	assert.Equal(t, appliedMig{tag: "v1.0.0", name: "mig_1"}, executor.appliedMigrations[0])
	assert.Equal(t, appliedMig{tag: "v1.0.0", name: "mig_2"}, executor.appliedMigrations[1])
}

func TestApply_ExecutesRollbackActions(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeRollbackMigration, Tag: "v1.0.0", Migration: mig("mig_3")},
			{Type: reconciler.ActionTypeRollbackMigration, Tag: "v1.0.0", Migration: mig("mig_2")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)

	require.NoError(t, err)
	require.Len(t, executor.rolledBack, 2)
	assert.Equal(t, appliedMig{tag: "v1.0.0", name: "mig_3"}, executor.rolledBack[0])
	assert.Equal(t, appliedMig{tag: "v1.0.0", name: "mig_2"}, executor.rolledBack[1])
}

func TestApply_ConfirmFuncReturnsFalse(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{}

	var buf bytes.Buffer

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithPromptFunc(confirmAlways(false)),
		changelogtodb.WithOutputWriter(&buf),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_1")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)

	require.NoError(t, err)
	assert.Empty(t, executor.appliedMigrations, "executor should not be called when confirm returns false")
	assert.Contains(t, buf.String(), "Migration Plan")
}

func TestApply_ConfirmFuncReturnsTrue(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{}

	var buf bytes.Buffer

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithPromptFunc(confirmAlways(true)),
		changelogtodb.WithOutputWriter(&buf),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_1")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)

	require.NoError(t, err)
	require.Len(t, executor.appliedMigrations, 1)
	assert.Equal(t, "mig_1", executor.appliedMigrations[0].name)
	assert.Contains(t, buf.String(), "Migration Plan")
}

func TestApply_ErrorFromExecutorApply(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{applyErr: errors.New("apply failed")}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_1")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to apply migration mig_1")
}

func TestApply_ErrorFromExecutorRollback(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{rollbackErr: errors.New("rollback failed")}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeRollbackMigration, Tag: "", Migration: mig("mig_1")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to rollback migration mig_1")
}

func TestApply_NoExecutorDatabaseImplementsMigrationExecutor(t *testing.T) {
	t.Parallel()

	database := &mockDBWithExecutor{
		mockStateWriter: mockStateWriter{
			mockStateGetter: mockStateGetter{
				state: &domains.Changelog{},
			},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		// No WithExecutor — should fall back to database as executor
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "v1.0.0", Migration: mig("mig_1")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)

	require.NoError(t, err)
	require.Len(t, database.appliedMigrations, 1)
	assert.Equal(t, appliedMig{tag: "v1.0.0", name: "mig_1"}, database.appliedMigrations[0])
}

func TestApply_NoExecutorDatabaseDoesNotImplement(t *testing.T) {
	t.Parallel()

	// Plain mockStateWriter does NOT implement MigrationExecutor.
	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		// No WithExecutor
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_1")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no migration executor available")
}

// ---------------------------------------------------------------------------
// Rollback tests
// ---------------------------------------------------------------------------

func TestRollback_ReversesOrder(t *testing.T) {
	t.Parallel()

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithLogger(discardLogger()),
	)

	dbState := &domains.Changelog{
		Revisions: []*domains.Migration{
			mig("mig_1"),
			mig("mig_2"),
			mig("mig_3"),
		},
	}

	result, err := rec.Rollback(t.Context(), dbState)

	require.NoError(t, err)
	require.Len(t, result.Actions, 3)

	assert.Equal(t, "mig_3", result.Actions[0].Migration.Name)
	assert.Equal(t, reconciler.ActionTypeRollbackMigration, result.Actions[0].Type)
	assert.Equal(t, "mig_2", result.Actions[1].Migration.Name)
	assert.Equal(t, reconciler.ActionTypeRollbackMigration, result.Actions[1].Type)
	assert.Equal(t, "mig_1", result.Actions[2].Migration.Name)
	assert.Equal(t, reconciler.ActionTypeRollbackMigration, result.Actions[2].Type)
}

func TestRollback_NilDatabaseState(t *testing.T) {
	t.Parallel()

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Rollback(t.Context(), nil)

	require.NoError(t, err)
	assert.False(t, result.HasActions())
}

func TestRollback_EmptyRevisions(t *testing.T) {
	t.Parallel()

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Rollback(t.Context(), &domains.Changelog{})

	require.NoError(t, err)
	assert.False(t, result.HasActions())
}

func TestRollback_WithTag(t *testing.T) {
	t.Parallel()

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithTag("v1.0.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	dbState := &domains.Changelog{
		Revisions: []*domains.Migration{
			mig("mig_1"),
			mig("mig_2"),
		},
	}

	result, err := rec.Rollback(t.Context(), dbState)

	require.NoError(t, err)
	require.Len(t, result.Actions, 2)

	for _, action := range result.Actions {
		assert.Equal(t, "v1.0.0", action.Tag)
	}
}

func TestRollback_SkipsNilRevisions(t *testing.T) {
	t.Parallel()

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithLogger(discardLogger()),
	)

	dbState := &domains.Changelog{
		Revisions: []*domains.Migration{
			mig("mig_1"),
			nil,
			mig("mig_3"),
		},
	}

	result, err := rec.Rollback(t.Context(), dbState)

	require.NoError(t, err)
	require.Len(t, result.Actions, 2)
	assert.Equal(t, "mig_3", result.Actions[0].Migration.Name)
	assert.Equal(t, "mig_1", result.Actions[1].Migration.Name)
}

// ---------------------------------------------------------------------------
// Full deploy scenario tests
// ---------------------------------------------------------------------------

func TestDeployScenario_ApplyV100(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("create_users", "h1:aaa", "h1:bbb"),
				migWithHash("create_orders", "h1:ccc", "h1:ddd"),
			},
		},
	}

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{Revisions: []*domains.Migration{}},
		},
	}

	executor := &mockExecutor{}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithTag("v1.0.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	// Reconcile
	result, err := rec.Reconcile(t.Context())
	require.NoError(t, err)
	require.Len(t, result.Actions, 2)

	// Apply
	err = rec.Apply(t.Context(), result)
	require.NoError(t, err)

	require.Len(t, executor.appliedMigrations, 2)
	assert.Equal(t, appliedMig{tag: "v1.0.0", name: "create_users"}, executor.appliedMigrations[0])
	assert.Equal(t, appliedMig{tag: "v1.0.0", name: "create_orders"}, executor.appliedMigrations[1])
}

func TestDeployScenario_ApplyV110(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("create_users", "h1:aaa", "h1:bbb"),
				migWithHash("create_orders", "h1:ccc", "h1:ddd"),
				migWithHash("add_email_column", "h1:eee", "h1:fff"),
			},
		},
	}

	// Database already has v1.0.0 migrations applied.
	database := &mockDBWithTagQuery{
		mockStateWriter: mockStateWriter{
			mockStateGetter: mockStateGetter{
				state: &domains.Changelog{
					Revisions: []*domains.Migration{
						migWithHash("create_users", "h1:aaa", "h1:bbb"),
						migWithHash("create_orders", "h1:ccc", "h1:ddd"),
					},
				},
			},
		},
		newerMigrations: []*domains.Migration{}, // No migrations newer than v1.1.0
	}

	executor := &mockExecutor{}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithTag("v1.1.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	// Reconcile
	result, err := rec.Reconcile(t.Context())
	require.NoError(t, err)
	require.Len(t, result.Actions, 1)
	assert.Equal(t, reconciler.ActionTypeApplyMigration, result.Actions[0].Type)
	assert.Equal(t, "add_email_column", result.Actions[0].Migration.Name)
	assert.Equal(t, "v1.1.0", result.Actions[0].Tag)

	// Apply
	err = rec.Apply(t.Context(), result)
	require.NoError(t, err)

	require.Len(t, executor.appliedMigrations, 1)
	assert.Equal(t, appliedMig{tag: "v1.1.0", name: "add_email_column"}, executor.appliedMigrations[0])
}

func TestDeployScenario_RollbackToV100(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("create_users", "h1:aaa", "h1:bbb"),
				migWithHash("create_orders", "h1:ccc", "h1:ddd"),
				migWithHash("add_email_column", "h1:eee", "h1:fff"),
			},
		},
	}

	// Database has all 3 migrations; the last one was tagged v1.1.0.
	// TagQueryProvider says add_email_column is newer than v1.0.0.
	database := &mockDBWithTagQuery{
		mockStateWriter: mockStateWriter{
			mockStateGetter: mockStateGetter{
				state: &domains.Changelog{
					Revisions: []*domains.Migration{
						migWithHash("create_users", "h1:aaa", "h1:bbb"),
						migWithHash("create_orders", "h1:ccc", "h1:ddd"),
						migWithHash("add_email_column", "h1:eee", "h1:fff"),
					},
				},
			},
		},
		newerMigrations: []*domains.Migration{
			mig("add_email_column"),
		},
	}

	executor := &mockExecutor{}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithTag("v1.0.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	// Reconcile — should produce rollback
	result, err := rec.Reconcile(t.Context())
	require.NoError(t, err)
	require.Len(t, result.Actions, 1)
	assert.Equal(t, reconciler.ActionTypeRollbackMigration, result.Actions[0].Type)
	assert.Equal(t, "add_email_column", result.Actions[0].Migration.Name)
	assert.Equal(t, "v1.0.0", result.Actions[0].Tag)

	// Apply the rollback
	err = rec.Apply(t.Context(), result)
	require.NoError(t, err)

	require.Len(t, executor.rolledBack, 1)
	assert.Equal(t, appliedMig{tag: "v1.0.0", name: "add_email_column"}, executor.rolledBack[0])
	assert.Empty(t, executor.appliedMigrations)
}

// ---------------------------------------------------------------------------
// Plan output tests
// ---------------------------------------------------------------------------

func TestApply_PrintsPlanWithConfirm(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{}

	var buf bytes.Buffer

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithPromptFunc(confirmAlways(true)),
		changelogtodb.WithOutputWriter(&buf),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "v2.0.0", Migration: mig("mig_1")},
			{Type: reconciler.ActionTypeRollbackMigration, Tag: "v2.0.0", Migration: mig("mig_2")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "Migration Plan")
	assert.Contains(t, output, "==============")
	assert.Contains(t, output, "mig_1")
	assert.Contains(t, output, "mig_2")
	assert.Contains(t, output, "Total: 2 migration(s) to apply")
}

func TestApply_NoPlanWithoutConfirmFunc(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{}

	var buf bytes.Buffer

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		// No WithPromptFunc
		changelogtodb.WithOutputWriter(&buf),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_1")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)
	require.NoError(t, err)

	// Without confirmFunc, printPlan is not called
	assert.Empty(t, buf.String())
}

func TestApply_BeforeApplyRunsAfterConfirmBeforeFirstAction(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{}

	var order []string

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(&hookRecordingExecutor{mockExecutor: executor, order: &order}),
		changelogtodb.WithPromptFunc(func(context.Context) bool {
			order = append(order, "confirm")

			return true
		}),
		changelogtodb.WithBeforeApply(func(context.Context) error {
			order = append(order, "beforeApply")

			return nil
		}),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_1")},
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_2")},
		},
		DryRun: true,
	}

	require.NoError(t, rec.Apply(t.Context(), result))
	assert.Equal(t, []string{"confirm", "beforeApply", "apply:mig_1", "apply:mig_2"}, order)
}

func TestApply_CancelSkipsBeforeApply(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	hookCalled := false
	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(&mockExecutor{}),
		changelogtodb.WithPromptFunc(confirmAlways(false)),
		changelogtodb.WithBeforeApply(func(context.Context) error {
			hookCalled = true

			return nil
		}),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_1")},
		},
		DryRun: true,
	}

	require.NoError(t, rec.Apply(t.Context(), result))
	assert.False(t, hookCalled, "a declined confirmation must not run beforeApply")
}

func TestApply_BeforeApplyErrorStopsExecution(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{}
	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithPromptFunc(confirmAlways(true)),
		changelogtodb.WithBeforeApply(func(context.Context) error {
			return errors.New("schema init failed")
		}),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_1")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)
	require.ErrorContains(t, err, "schema init failed")
	assert.Empty(t, executor.appliedMigrations)
}

type hookRecordingExecutor struct {
	*mockExecutor

	order *[]string
}

func (e *hookRecordingExecutor) ApplyMigration(ctx context.Context, tag string, m *domains.Migration) error {
	*e.order = append(*e.order, "apply:"+m.Name)

	return e.mockExecutor.ApplyMigration(ctx, tag, m)
}

type rollbackPlannerExecutor struct {
	*mockExecutor

	planErr error
	order   *[]string
}

func (e *rollbackPlannerExecutor) PlanRollback(
	_ context.Context, _ string, _ []*domains.Migration, _ bool,
) error {
	if e.order != nil {
		*e.order = append(*e.order, "planRollback")
	}

	return e.planErr
}

func TestApply_RollbackPreflightFailureSkipsBeforeApply(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &rollbackPlannerExecutor{
		mockExecutor: &mockExecutor{},
		planErr:      errors.New("incomplete rollback archive"),
	}

	hookCalled := false

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithPromptFunc(confirmAlways(true)),
		changelogtodb.WithBeforeApply(func(context.Context) error {
			hookCalled = true

			return nil
		}),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeRollbackMigration, Tag: "v1.0.0", Migration: mig("mig_2")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)
	require.ErrorContains(t, err, "incomplete rollback archive")
	assert.False(t, hookCalled, "a failed rollback preflight must not run beforeApply")
	assert.Empty(t, executor.rolledBack, "a failed rollback preflight must not execute rollback SQL")
}

func TestApply_RollbackPreflightCompletesBeforeBeforeApply(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	var order []string

	executor := &rollbackPlannerExecutor{
		mockExecutor: &mockExecutor{},
		order:        &order,
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithPromptFunc(func(context.Context) bool {
			order = append(order, "confirm")

			return true
		}),
		changelogtodb.WithBeforeApply(func(context.Context) error {
			order = append(order, "beforeApply")

			return nil
		}),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeRollbackMigration, Tag: "v1.0.0", Migration: mig("mig_2")},
		},
		DryRun: true,
	}

	require.NoError(t, rec.Apply(t.Context(), result))
	assert.Equal(t, []string{"confirm", "planRollback", "beforeApply"}, order)
	assert.Equal(t, []appliedMig{{tag: "v1.0.0", name: "mig_2"}}, executor.rolledBack)
}

// ---------------------------------------------------------------------------
// Mixed apply+rollback in single result
// ---------------------------------------------------------------------------

func TestApply_MixedApplyAndRollbackActions(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeRollbackMigration, Tag: "", Migration: mig("mig_3")},
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_4")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)
	require.NoError(t, err)

	require.Len(t, executor.rolledBack, 1)
	assert.Equal(t, "mig_3", executor.rolledBack[0].name)

	require.Len(t, executor.appliedMigrations, 1)
	assert.Equal(t, "mig_4", executor.appliedMigrations[0].name)
}

// ---------------------------------------------------------------------------
// Apply stops on first error
// ---------------------------------------------------------------------------

func TestApply_StopsOnFirstApplyError(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{applyErr: errors.New("boom")}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_1")},
			{Type: reconciler.ActionTypeApplyMigration, Tag: "", Migration: mig("mig_2")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)

	require.Error(t, err)
	// Only the first migration should have been attempted
	require.Len(t, executor.appliedMigrations, 1)
	assert.Equal(t, "mig_1", executor.appliedMigrations[0].name)
}

func TestApply_StopsOnFirstRollbackError(t *testing.T) {
	t.Parallel()

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	executor := &mockExecutor{rollbackErr: errors.New("boom")}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithDatabase(database),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithLogger(discardLogger()),
	)

	result := &reconciler.ReconcileResult{
		Actions: []*reconciler.Action{
			{Type: reconciler.ActionTypeRollbackMigration, Tag: "", Migration: mig("mig_2")},
			{Type: reconciler.ActionTypeRollbackMigration, Tag: "", Migration: mig("mig_1")},
		},
		DryRun: true,
	}

	err := rec.Apply(t.Context(), result)

	require.Error(t, err)
	require.Len(t, executor.rolledBack, 1)
	assert.Equal(t, "mig_2", executor.rolledBack[0].name)
}

// ---------------------------------------------------------------------------
// DryRun flag propagation
// ---------------------------------------------------------------------------

func TestReconcile_ResultIsDryRun(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{mig("mig_1")},
		},
	}

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	assert.True(t, result.DryRun, "reconcile result should be marked as dry run")
}

func TestRollback_ResultIsDryRun(t *testing.T) {
	t.Parallel()

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Rollback(t.Context(), &domains.Changelog{
		Revisions: []*domains.Migration{mig("mig_1")},
	})

	require.NoError(t, err)
	assert.True(t, result.DryRun, "rollback result should be marked as dry run")
}

// ---------------------------------------------------------------------------
// Edge cases
// ---------------------------------------------------------------------------

func TestReconcile_BothStatesEmpty(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{},
	}

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	assert.False(t, result.HasActions())
}

func TestReconcile_NilDatabaseRevisions(t *testing.T) {
	t.Parallel()

	changelog := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{mig("mig_1")},
		},
	}

	database := &mockStateWriter{
		mockStateGetter: mockStateGetter{
			state: &domains.Changelog{Revisions: nil},
		},
	}

	rec := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelog),
		changelogtodb.WithDatabase(database),
		changelogtodb.WithLogger(discardLogger()),
	)

	result, err := rec.Reconcile(t.Context())

	require.NoError(t, err)
	require.Len(t, result.Actions, 1)
	assert.Equal(t, "mig_1", result.Actions[0].Migration.Name)
}

func TestDeployScenario_FullLifecycle(t *testing.T) {
	t.Parallel()

	// Simulates: deploy v1.0.0 (2 migs), deploy v1.1.0 (1 more mig),
	// then rollback to v1.0.0.

	executor := &mockExecutor{}

	// --- Step 1: Deploy v1.0.0 ---
	changelogV1 := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("create_users", "h1:aaa", "h1:bbb"),
				migWithHash("create_orders", "h1:ccc", "h1:ddd"),
			},
		},
	}

	dbEmpty := &mockDBWithTagQuery{
		mockStateWriter: mockStateWriter{
			mockStateGetter: mockStateGetter{
				state: &domains.Changelog{Revisions: []*domains.Migration{}},
			},
		},
		newerMigrations: []*domains.Migration{},
	}

	recV1 := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelogV1),
		changelogtodb.WithDatabase(dbEmpty),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithTag("v1.0.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	resultV1, err := recV1.Reconcile(t.Context())
	require.NoError(t, err)
	require.Len(t, resultV1.Actions, 2)

	err = recV1.Apply(t.Context(), resultV1)
	require.NoError(t, err)
	require.Len(t, executor.appliedMigrations, 2)

	// --- Step 2: Deploy v1.1.0 ---
	executor.appliedMigrations = nil // Reset

	changelogV11 := &mockStateGetter{
		state: &domains.Changelog{
			Revisions: []*domains.Migration{
				migWithHash("create_users", "h1:aaa", "h1:bbb"),
				migWithHash("create_orders", "h1:ccc", "h1:ddd"),
				migWithHash("add_email", "h1:eee", "h1:fff"),
			},
		},
	}

	dbAfterV1 := &mockDBWithTagQuery{
		mockStateWriter: mockStateWriter{
			mockStateGetter: mockStateGetter{
				state: &domains.Changelog{
					Revisions: []*domains.Migration{
						migWithHash("create_users", "h1:aaa", "h1:bbb"),
						migWithHash("create_orders", "h1:ccc", "h1:ddd"),
					},
				},
			},
		},
		newerMigrations: []*domains.Migration{},
	}

	recV11 := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelogV11),
		changelogtodb.WithDatabase(dbAfterV1),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithTag("v1.1.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	resultV11, err := recV11.Reconcile(t.Context())
	require.NoError(t, err)
	require.Len(t, resultV11.Actions, 1)
	assert.Equal(t, "add_email", resultV11.Actions[0].Migration.Name)

	err = recV11.Apply(t.Context(), resultV11)
	require.NoError(t, err)
	require.Len(t, executor.appliedMigrations, 1)

	// --- Step 3: Rollback to v1.0.0 ---
	executor.appliedMigrations = nil
	executor.rolledBack = nil

	dbAfterV11 := &mockDBWithTagQuery{
		mockStateWriter: mockStateWriter{
			mockStateGetter: mockStateGetter{
				state: &domains.Changelog{
					Revisions: []*domains.Migration{
						migWithHash("create_users", "h1:aaa", "h1:bbb"),
						migWithHash("create_orders", "h1:ccc", "h1:ddd"),
						migWithHash("add_email", "h1:eee", "h1:fff"),
					},
				},
			},
		},
		newerMigrations: []*domains.Migration{
			mig("add_email"),
		},
	}

	recRollback := changelogtodb.NewReconciler(
		changelogtodb.WithChangelog(changelogV11),
		changelogtodb.WithDatabase(dbAfterV11),
		changelogtodb.WithExecutor(executor),
		changelogtodb.WithTag("v1.0.0"),
		changelogtodb.WithLogger(discardLogger()),
	)

	resultRollback, err := recRollback.Reconcile(t.Context())
	require.NoError(t, err)
	require.Len(t, resultRollback.Actions, 1)
	assert.Equal(t, reconciler.ActionTypeRollbackMigration, resultRollback.Actions[0].Type)
	assert.Equal(t, "add_email", resultRollback.Actions[0].Migration.Name)

	err = recRollback.Apply(t.Context(), resultRollback)
	require.NoError(t, err)
	require.Len(t, executor.rolledBack, 1)
	assert.Equal(t, appliedMig{tag: "v1.0.0", name: "add_email"}, executor.rolledBack[0])
	assert.Empty(t, executor.appliedMigrations)
}
