package repair_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/repair"
)

type fakeRevision struct {
	tag      string
	name     string
	checksum string
	downSQL  string
	active   bool
}

type fakeRepo struct {
	ops         map[uuid.UUID]migraine.RepairOperation
	revisions   []fakeRevision
	listErr     error
	getErr      error
	completeErr error
	abortErr    error
	calls       []string
}

func (r *fakeRepo) ListRepairOperations(_ context.Context) ([]migraine.RepairOperation, error) {
	r.calls = append(r.calls, "list")
	if r.listErr != nil {
		return nil, r.listErr
	}

	ops := make([]migraine.RepairOperation, 0, len(r.ops))
	for _, op := range r.ops {
		ops = append(ops, op)
	}

	return ops, nil
}

func (r *fakeRepo) GetRepairOperation(_ context.Context, id uuid.UUID) (*migraine.RepairOperation, error) {
	r.calls = append(r.calls, "get")
	if r.getErr != nil {
		return nil, r.getErr
	}

	op, ok := r.ops[id]
	if !ok {
		return nil, migraine.ErrRepairOperationNotFound
	}

	return &op, nil
}

func (r *fakeRepo) CompleteRepairOperation(_ context.Context, id uuid.UUID) error {
	r.calls = append(r.calls, "complete")
	if r.completeErr != nil {
		return r.completeErr
	}

	op, ok := r.ops[id]
	if !ok {
		return migraine.ErrRepairOperationNotFound
	}

	switch op.Direction {
	case migraine.RepairDirectionUp:
		if !r.hasActiveRevision(op.Name, op.Checksum) {
			r.revisions = append(r.revisions, fakeRevision{
				tag:      op.Tag,
				name:     op.Name,
				checksum: op.Checksum,
				downSQL:  op.DownSQL,
				active:   true,
			})
		}
	case migraine.RepairDirectionDown:
		for i := range r.revisions {
			if r.revisions[i].name == op.Name {
				r.revisions[i].active = false
			}
		}
	}

	delete(r.ops, id)

	return nil
}

func (r *fakeRepo) AbortRepairOperation(_ context.Context, id uuid.UUID) error {
	r.calls = append(r.calls, "abort")
	if r.abortErr != nil {
		return r.abortErr
	}

	op, ok := r.ops[id]
	if !ok {
		return migraine.ErrRepairOperationNotFound
	}

	switch op.Direction {
	case migraine.RepairDirectionUp:
		for i := range r.revisions {
			if r.revisions[i].name == op.Name {
				r.revisions[i].active = false
			}
		}
	case migraine.RepairDirectionDown:
		if len(r.activeRevisions(op.Name)) == 0 {
			r.revisions = append(r.revisions, fakeRevision{
				tag:      op.Tag,
				name:     op.Name,
				checksum: op.Checksum,
				downSQL:  op.DownSQL,
				active:   true,
			})
		}
	}

	delete(r.ops, id)

	return nil
}

func (r *fakeRepo) hasActiveRevision(name, checksum string) bool {
	for _, rev := range r.revisions {
		if rev.active && rev.name == name && (checksum == "" || rev.checksum == checksum) {
			return true
		}
	}

	return false
}

func (r *fakeRepo) activeRevisions(name string) []fakeRevision {
	var out []fakeRevision
	for _, rev := range r.revisions { //nolint:wsl_v5 // loop follows the accumulator declaration
		if rev.active && rev.name == name {
			out = append(out, rev)
		}
	}

	return out
}

func newFakeRepo(op migraine.RepairOperation) *fakeRepo {
	return &fakeRepo{
		ops: map[uuid.UUID]migraine.RepairOperation{op.ID: op},
		revisions: []fakeRevision{{
			tag:      "v1.0.0",
			name:     "0001_existing",
			checksum: "h2:existing",
			active:   true,
		}},
	}
}

func allowConfirm(context.Context) bool { return true }

func TestParseOutcome(t *testing.T) {
	t.Parallel()

	for _, valid := range []repair.Outcome{repair.OutcomeCompleted, repair.OutcomeNotCompleted} {
		got, err := repair.ParseOutcome(string(valid))
		require.NoError(t, err)
		assert.Equal(t, valid, got)
	}

	for _, invalid := range []string{"", "done", "Completed", "abort", "yes"} {
		_, err := repair.ParseOutcome(invalid)
		require.Error(t, err, "outcome %q must be rejected", invalid)
	}
}

func TestResolve_UpCompletedCreatesActiveRevisionWithSavedChecksumAndDownSQL(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	op := migraine.RepairOperation{
		ID:        id,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1.2.0",
		Name:      "0002_concurrent_up",
		Checksum:  "h2:up-checksum",
		DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;",
	}
	repo := newFakeRepo(op)

	var out bytes.Buffer

	uc := repair.New(repo, repair.WithConfirmFunc(allowConfirm), repair.WithOutput(&out))
	require.NoError(t, uc.Resolve(t.Context(), id, repair.OutcomeCompleted))

	require.Empty(t, repo.ops, "marker must be removed")
	require.Len(t, repo.activeRevisions("0002_concurrent_up"), 1)
	rev := repo.activeRevisions("0002_concurrent_up")[0]
	assert.Equal(t, "v1.2.0", rev.tag)
	assert.Equal(t, "h2:up-checksum", rev.checksum)
	assert.Equal(t, "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;", rev.downSQL)
	assert.Contains(t, out.String(), id.String())
	assert.Contains(t, out.String(), "0002_concurrent_up")
	assert.Contains(t, out.String(), "completed")
}

func TestResolve_UpNotCompletedOnlyRemovesMarker(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	op := migraine.RepairOperation{
		ID:        id,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1.2.0",
		Name:      "0002_concurrent_up",
		Checksum:  "h2:up-checksum",
		DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;",
	}
	repo := newFakeRepo(op)
	uc := repair.New(repo, repair.WithConfirmFunc(allowConfirm), repair.WithOutput(&bytes.Buffer{}))

	require.NoError(t, uc.Resolve(t.Context(), id, repair.OutcomeNotCompleted))

	require.Empty(t, repo.ops)
	assert.Empty(t, repo.activeRevisions("0002_concurrent_up"), "not-completed UP must not create a revision")
	assert.Equal(t, []string{"get", "abort"}, repo.calls)
}

func TestResolve_DownCompletedSoftDeletesActiveRevision(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	op := migraine.RepairOperation{
		ID:        id,
		Direction: migraine.RepairDirectionDown,
		Tag:       "v1.0.0",
		Name:      "0001_existing",
		Checksum:  "h2:down-checksum",
		DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_existing;",
	}
	repo := newFakeRepo(op)
	uc := repair.New(repo, repair.WithConfirmFunc(allowConfirm), repair.WithOutput(&bytes.Buffer{}))

	require.NoError(t, uc.Resolve(t.Context(), id, repair.OutcomeCompleted))

	require.Empty(t, repo.ops)
	assert.Empty(t, repo.activeRevisions("0001_existing"), "completed DOWN must retire the active revision")
	assert.Equal(t, []string{"get", "complete"}, repo.calls)
}

func TestResolve_DownNotCompletedKeepsActiveRevision(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	op := migraine.RepairOperation{
		ID:        id,
		Direction: migraine.RepairDirectionDown,
		Tag:       "v1.0.0",
		Name:      "0001_existing",
	}
	repo := newFakeRepo(op)
	uc := repair.New(repo, repair.WithConfirmFunc(allowConfirm), repair.WithOutput(&bytes.Buffer{}))

	require.NoError(t, uc.Resolve(t.Context(), id, repair.OutcomeNotCompleted))

	require.Empty(t, repo.ops)
	assert.Len(t, repo.activeRevisions("0001_existing"), 1, "not-completed DOWN must keep the active revision")
	assert.Equal(t, []string{"get", "abort"}, repo.calls)
}

func TestResolve_UpNotCompletedAfterCommittedBookkeepingSoftDeletesActiveRevision(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	op := migraine.RepairOperation{
		ID:        id,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1.2.0",
		Name:      "0002_concurrent_up",
		Checksum:  "h2:up-checksum",
		DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;",
	}
	repo := newFakeRepo(op)
	// The non-transactional SQL and revision INSERT committed before the crash,
	// and the operator has since manually undone the SQL.
	repo.revisions = append(repo.revisions, fakeRevision{
		tag:      op.Tag,
		name:     op.Name,
		checksum: op.Checksum,
		downSQL:  op.DownSQL,
		active:   true,
	})

	var out bytes.Buffer

	uc := repair.New(repo, repair.WithConfirmFunc(allowConfirm), repair.WithOutput(&out))
	require.NoError(t, uc.Resolve(t.Context(), id, repair.OutcomeNotCompleted))

	require.Empty(t, repo.ops)
	assert.Empty(t, repo.activeRevisions("0002_concurrent_up"),
		"not-completed UP after committed bookkeeping must soft-delete the stale active revision")
	assert.Contains(t, out.String(), "soft-delete active revision")
}

func TestResolve_DownNotCompletedAfterCommittedSoftDeleteRestoresActiveRevision(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	op := migraine.RepairOperation{
		ID:        id,
		Direction: migraine.RepairDirectionDown,
		Tag:       "v1.0.0",
		Name:      "0001_existing",
		Checksum:  "h2:down-checksum",
		DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_existing;",
	}
	repo := newFakeRepo(op)
	// The non-transactional DOWN and soft-delete committed before the crash,
	// and the operator has since manually restored the database object.
	repo.revisions[0].active = false

	var out bytes.Buffer

	uc := repair.New(repo, repair.WithConfirmFunc(allowConfirm), repair.WithOutput(&out))
	require.NoError(t, uc.Resolve(t.Context(), id, repair.OutcomeNotCompleted))

	require.Empty(t, repo.ops)
	restored := repo.activeRevisions("0001_existing")
	require.Len(t, restored, 1, "not-completed DOWN after committed soft-delete must restore the active revision")
	assert.Equal(t, "v1.0.0", restored[0].tag)
	assert.Equal(t, "h2:down-checksum", restored[0].checksum)
	assert.Equal(t, "DROP INDEX CONCURRENTLY IF EXISTS idx_existing;", restored[0].downSQL)
	assert.Contains(t, out.String(), "restore active revision")
}

func TestResolve_UnknownIDAndInvalidOutcomeLeaveStateUnchanged(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	op := migraine.RepairOperation{
		ID:        id,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1.2.0",
		Name:      "0002_concurrent_up",
		Checksum:  "h2:up-checksum",
	}
	repo := newFakeRepo(op)
	uc := repair.New(repo, repair.WithConfirmFunc(allowConfirm), repair.WithOutput(&bytes.Buffer{}))

	err := uc.Resolve(t.Context(), uuid.New(), repair.OutcomeCompleted)
	require.ErrorIs(t, err, migraine.ErrRepairOperationNotFound)
	assert.Empty(t, repo.activeRevisions("0002_concurrent_up"))
	assert.Len(t, repo.ops, 1)
	assert.Equal(t, []string{"get"}, repo.calls)

	repo.calls = nil
	err = uc.Resolve(t.Context(), id, repair.Outcome("done"))
	require.Error(t, err)
	assert.Empty(t, repo.calls, "invalid outcome must fail before reading or writing the repository")
	assert.Len(t, repo.ops, 1)
}

func TestResolve_DeclinedConfirmationLeavesStateUnchanged(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	op := migraine.RepairOperation{
		ID:        id,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1.2.0",
		Name:      "0002_concurrent_up",
		Checksum:  "h2:up-checksum",
		DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;",
	}
	repo := newFakeRepo(op)

	var out bytes.Buffer

	uc := repair.New(repo,
		repair.WithConfirmFunc(func(context.Context) bool { return false }),
		repair.WithOutput(&out),
	)
	require.NoError(t, uc.Resolve(t.Context(), id, repair.OutcomeCompleted))

	assert.Equal(t, []string{"get"}, repo.calls, "declining confirmation must not mutate the database")
	assert.Len(t, repo.ops, 1)
	assert.Empty(t, repo.activeRevisions("0002_concurrent_up"))
	assert.Contains(t, out.String(), "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;")
	assert.Contains(t, out.String(), "Cancelled")
}

func TestResolve_WithoutConfirmFuncDoesNotMutate(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	repo := newFakeRepo(migraine.RepairOperation{
		ID:        id,
		Direction: migraine.RepairDirectionUp,
		Name:      "0002_concurrent_up",
	})
	uc := repair.New(repo, repair.WithOutput(&bytes.Buffer{}))

	require.NoError(t, uc.Resolve(t.Context(), id, repair.OutcomeCompleted))
	assert.Equal(t, []string{"get"}, repo.calls)
	assert.Len(t, repo.ops, 1)
}

func TestResolve_AlreadyBookkeptCrashedRunDoesNotDuplicateRevision(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	op := migraine.RepairOperation{
		ID:        id,
		Direction: migraine.RepairDirectionUp,
		Tag:       "v1.0.0",
		Name:      "0003_crash",
		Checksum:  "h2:crash-up",
		DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_crash;",
	}
	repo := newFakeRepo(op)
	// Simulate a crash after the non-transactional SQL and revision INSERT
	// committed, but before the repair marker could be deleted.
	repo.revisions = append(repo.revisions, fakeRevision{
		tag:      op.Tag,
		name:     op.Name,
		checksum: op.Checksum,
		downSQL:  op.DownSQL,
		active:   true,
	})

	uc := repair.New(repo, repair.WithConfirmFunc(allowConfirm), repair.WithOutput(&bytes.Buffer{}))
	require.NoError(t, uc.Resolve(t.Context(), id, repair.OutcomeCompleted))

	require.Empty(t, repo.ops, "repeat completed must still clear the leftover marker")
	assert.Len(t, repo.activeRevisions("0003_crash"), 1, "repeat completed must not insert a duplicate revision")
}

func TestResolve_RepositoryErrorIsSurfaced(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	repo := newFakeRepo(migraine.RepairOperation{
		ID:        id,
		Direction: migraine.RepairDirectionUp,
		Name:      "0002_concurrent_up",
	})
	repo.completeErr = errors.New("injected commit failure")
	uc := repair.New(repo, repair.WithConfirmFunc(allowConfirm), repair.WithOutput(&bytes.Buffer{}))

	err := uc.Resolve(t.Context(), id, repair.OutcomeCompleted)
	require.ErrorContains(t, err, "injected commit failure")
	assert.Len(t, repo.ops, 1, "failed completion must leave the marker in place")
}

func TestList_ReturnsOperations(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	repo := newFakeRepo(migraine.RepairOperation{ID: id, Direction: migraine.RepairDirectionDown, Name: "0001_existing"})
	uc := repair.New(repo, repair.WithOutput(&bytes.Buffer{}))

	ops, err := uc.List(t.Context())
	require.NoError(t, err)
	require.Len(t, ops, 1)
	assert.Equal(t, id, ops[0].ID)
}
