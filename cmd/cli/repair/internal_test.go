package repair

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/cmd/cli/root"
	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	repairuc "github.com/thegorangers/migraine/internal/usecases/repair"
)

//nolint:gosec // fake credential used to assert the DSN is never printed
const testDSN = "postgres://migraine:supersecret-password@db.internal:5432/service?sslmode=disable"

type memoryRepo struct {
	ops      map[uuid.UUID]migraine.RepairOperation
	revision []string
	active   bool
}

var _ repairuc.Repository = (*memoryRepo)(nil)

func (r *memoryRepo) ListRepairOperations(context.Context) ([]migraine.RepairOperation, error) {
	ops := make([]migraine.RepairOperation, 0, len(r.ops))

	for _, op := range r.ops {
		ops = append(ops, op)
	}

	return ops, nil
}

func (r *memoryRepo) GetRepairOperation(_ context.Context, id uuid.UUID) (*migraine.RepairOperation, error) {
	op, ok := r.ops[id]
	if !ok {
		return nil, migraine.ErrRepairOperationNotFound
	}

	return &op, nil
}

func (r *memoryRepo) CompleteRepairOperation(_ context.Context, id uuid.UUID) error {
	op, ok := r.ops[id]
	if !ok {
		return migraine.ErrRepairOperationNotFound
	}

	if op.Direction == migraine.RepairDirectionUp && !r.active {
		r.revision = []string{op.Tag, op.Name, op.Checksum, op.DownSQL}
		r.active = true
	}

	if op.Direction == migraine.RepairDirectionDown {
		r.active = false
	}

	delete(r.ops, id)

	return nil
}

func (r *memoryRepo) AbortRepairOperation(_ context.Context, id uuid.UUID) error {
	if _, ok := r.ops[id]; !ok {
		return migraine.ErrRepairOperationNotFound
	}

	delete(r.ops, id)

	return nil
}

func executeRepairCommand(t *testing.T, repo repairuc.Repository, args ...string) (string, error) {
	t.Helper()

	opener := func(context.Context, string) (repairuc.Repository, func(), error) {
		if repo == nil {
			return nil, nil, errors.New("unexpected database connection")
		}

		return repo, func() {}, nil
	}

	v := viper.New()
	v.Set(consts.DSNFlag, testDSN)

	rootCmd, err := root.NewCommand(v)
	require.NoError(t, err)

	cmd, err := newCommand(v, opener)
	require.NoError(t, err)

	rootCmd.AddCommand(cmd)
	rootCmd.SetArgs(append([]string{commandName}, args...))

	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetIn(strings.NewReader(""))

	err = rootCmd.Execute()

	return out.String(), err
}

func TestRepairList_PrintsIDDirectionAndNameWithoutDSN(t *testing.T) {
	t.Parallel()

	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	repo := &memoryRepo{
		ops: map[uuid.UUID]migraine.RepairOperation{
			id: {
				ID:        id,
				Direction: migraine.RepairDirectionUp,
				Tag:       "v1.2.0",
				Name:      "0002_concurrent_up",
				Checksum:  "h2:up-checksum",
				DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;",
				CreatedAt: time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC),
			},
		},
	}

	out, err := executeRepairCommand(t, repo, listCommandName)
	require.NoError(t, err)
	assert.Contains(t, out, id.String())
	assert.Contains(t, out, "up")
	assert.Contains(t, out, "0002_concurrent_up")
	assert.NotContains(t, out, testDSN)
	assert.NotContains(t, out, "supersecret-password")
}

func TestRepairList_Empty(t *testing.T) {
	t.Parallel()

	out, err := executeRepairCommand(t, &memoryRepo{ops: map[uuid.UUID]migraine.RepairOperation{}}, listCommandName)
	require.NoError(t, err)
	assert.Contains(t, out, "No unresolved repair operations")
}

func TestRepairResolve_ValidationDoesNotConnectOrMutate(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{resolveCommandName, "--outcome", "completed"},
		{resolveCommandName, "--id", "0002_concurrent_up", "--outcome", "completed"},
		{resolveCommandName, "--id", "not-a-uuid", "--outcome", "completed"},
		{resolveCommandName, "--id", uuid.NewString(), "--outcome", "done"},
		{resolveCommandName, "--id", uuid.NewString()},
	} {
		_, err := executeRepairCommand(t, nil, args...)
		require.Error(t, err, "args %v must be rejected before opening a connection", args)
	}
}

func TestRepairResolve_WithoutYesDeclinedPromptLeavesStateUnchanged(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	repo := &memoryRepo{
		ops: map[uuid.UUID]migraine.RepairOperation{
			id: {
				ID:        id,
				Direction: migraine.RepairDirectionUp,
				Tag:       "v1.2.0",
				Name:      "0002_concurrent_up",
				Checksum:  "h2:up-checksum",
				DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;",
			},
		},
	}

	v := viper.New()
	v.Set(consts.DSNFlag, testDSN)
	rootCmd, err := root.NewCommand(v)
	require.NoError(t, err)
	cmd, err := newCommand(v, func(context.Context, string) (repairuc.Repository, func(), error) {
		return repo, func() {}, nil
	})
	require.NoError(t, err)
	rootCmd.AddCommand(cmd)
	rootCmd.SetArgs([]string{
		commandName, resolveCommandName,
		"--id", id.String(),
		"--outcome", "completed",
	})

	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetIn(strings.NewReader("n\n"))

	require.NoError(t, rootCmd.Execute())
	assert.Len(t, repo.ops, 1, "answering no without --yes must leave the marker untouched")
	assert.False(t, repo.active)
	assert.Contains(t, out.String(), "0002_concurrent_up")
	assert.Contains(t, out.String(), "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;")
	assert.NotContains(t, out.String(), "supersecret-password")
}

func TestRepairResolve_WithYesAppliesOutcome(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	repo := &memoryRepo{
		ops: map[uuid.UUID]migraine.RepairOperation{
			id: {
				ID:        id,
				Direction: migraine.RepairDirectionUp,
				Tag:       "v1.2.0",
				Name:      "0002_concurrent_up",
				Checksum:  "h2:up-checksum",
				DownSQL:   "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;",
			},
		},
	}

	out, err := executeRepairCommand(t, repo,
		resolveCommandName, "--id", id.String(), "--outcome", "completed", "--yes")
	require.NoError(t, err)
	require.Empty(t, repo.ops)
	assert.True(t, repo.active)
	assert.Equal(t, []string{
		"v1.2.0", "0002_concurrent_up", "h2:up-checksum", "DROP INDEX CONCURRENTLY IF EXISTS idx_concurrent;",
	}, repo.revision)
	assert.NotContains(t, out, "supersecret-password")
}

func TestRepairResolve_UnknownIDLeavesStateUnchanged(t *testing.T) {
	t.Parallel()

	repo := &memoryRepo{ops: map[uuid.UUID]migraine.RepairOperation{}}
	_, err := executeRepairCommand(t, repo,
		resolveCommandName, "--id", uuid.NewString(), "--outcome", "not-completed", "-y")
	require.Error(t, err)
}

func TestRepairResolve_EOFWithoutYesCancels(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	repo := &memoryRepo{
		ops: map[uuid.UUID]migraine.RepairOperation{
			id: {ID: id, Direction: migraine.RepairDirectionUp, Name: "0002_concurrent_up"},
		},
	}

	out, err := executeRepairCommand(t, repo,
		resolveCommandName, "--id", id.String(), "--outcome", "completed")
	require.NoError(t, err)
	assert.Len(t, repo.ops, 1)
	assert.Contains(t, out, "Cancelled")
}
