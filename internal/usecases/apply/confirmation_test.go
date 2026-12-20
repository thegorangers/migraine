package apply_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
	"github.com/thegorangers/migraine/internal/usecases/apply"
	"github.com/thegorangers/migraine/internal/utils"
)

// confirmationRepo records the order of schema initialization, baselining and
// execution so tests can prove no write happens before the user confirms.
type confirmationRepo struct {
	events    []string
	applied   []string
	revisions []*domains.Migration
	newer     []*domains.Migration
}

func (r *confirmationRepo) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (r *confirmationRepo) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("raw queries are not used by apply")
}

func (r *confirmationRepo) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

func (r *confirmationRepo) AcquireApplySessionLock(context.Context) (func(), error) {
	return func() {}, nil
}

func (r *confirmationRepo) ListRepairOperations(context.Context) ([]migraine.RepairOperation, error) {
	return nil, nil
}

func (r *confirmationRepo) CreateMigraineRevisionsTable(context.Context) error {
	r.events = append(r.events, "create")

	return nil
}

func (r *confirmationRepo) BaselineUntaggedRevisions(context.Context, string) (int64, error) {
	r.events = append(r.events, "baseline")

	return 1, nil
}

func (r *confirmationRepo) GetRevisions(context.Context) (*domains.Changelog, error) {
	return &domains.Changelog{Revisions: r.revisions}, nil
}

func (r *confirmationRepo) GetRevisionsNewerThanTag(context.Context, string) ([]*domains.Migration, error) {
	return r.newer, nil
}

func (r *confirmationRepo) ListActiveTags(context.Context) ([]string, error) {
	return nil, nil
}

func (r *confirmationRepo) GetDownSQL(context.Context, string, string) (string, error) {
	return "DROP TABLE t0002_extra;", nil
}

func (r *confirmationRepo) ApplyMigrationFromFile(
	_ context.Context, _ string, m *domains.Migration, _, _ string,
) error {
	r.events = append(r.events, "apply:"+m.Name)
	r.applied = append(r.applied, m.Name)

	return nil
}

func (r *confirmationRepo) RollbackMigrationFromFile(
	_ context.Context, _ string, m *domains.Migration, _ string,
) error {
	r.events = append(r.events, "rollback:"+m.Name)

	return nil
}

func confirmationDir(t *testing.T, extra ...string) string {
	t.Helper()

	up1 := "CREATE TABLE t0001_init (id int);\n"
	up2 := "CREATE TABLE t0002_next (id int);\n"
	changelog := "revisions:\n" +
		"  - name: 0001_init\n" +
		"    hash:\n" +
		"      up: " + utils.CalcH2([]byte(up1)) + "\n"
	files := map[string]string{"0001_init.up.sql": up1}

	if len(extra) > 0 {
		changelog += "  - name: 0002_next\n" +
			"    hash:\n" +
			"      up: " + utils.CalcH2([]byte(up2)) + "\n"
		files["0002_next.up.sql"] = up2
	}

	dir, _ := write(t, changelog, files)

	return dir
}

func discardApplyLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func TestCancelDoesNotInitializeOrBaseline(t *testing.T) {
	t.Parallel()

	repo := &confirmationRepo{}
	prompted := false

	err := apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(confirmationDir(t, "next")),
		apply.WithTag("v1.0.0"),
		apply.WithConfirmFunc(func(context.Context) bool {
			prompted = true

			return false
		}),
		apply.WithLogger(discardApplyLogger()),
		apply.WithOutput(io.Discard),
	).Execute(t.Context())

	require.NoError(t, err)
	assert.True(t, prompted, "pending migrations must be presented for confirmation")
	assert.Empty(t, repo.events, "cancelling the plan must not initialize schema, baseline or apply")
}

func TestAcceptInitializesThenBaselinesThenApplies(t *testing.T) {
	t.Parallel()

	repo := &confirmationRepo{}

	var order []string

	err := apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(confirmationDir(t, "next")),
		apply.WithTag("v1.0.0"),
		apply.WithConfirmFunc(func(context.Context) bool {
			order = append(order, "confirm")

			return true
		}),
		apply.WithLogger(discardApplyLogger()),
		apply.WithOutput(io.Discard),
	).Execute(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []string{"confirm"}, order)
	assert.Equal(t, []string{"create", "baseline", "apply:0001_init", "apply:0002_next"}, repo.events)
	assert.Equal(t, []string{"0001_init", "0002_next"}, repo.applied)
}

func TestNoOpDoesNotInitializeOrBaseline(t *testing.T) {
	t.Parallel()

	repo := &confirmationRepo{
		revisions: []*domains.Migration{
			{Name: "0001_init"},
			{Name: "0002_next"},
		},
	}
	prompted := false

	err := apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(confirmationDir(t, "next")),
		apply.WithTag("v1.0.0"),
		apply.WithConfirmFunc(func(context.Context) bool {
			prompted = true

			return true
		}),
		apply.WithLogger(discardApplyLogger()),
		apply.WithOutput(io.Discard),
	).Execute(t.Context())

	require.NoError(t, err)
	assert.False(t, prompted, "an up-to-date database has no plan to confirm")
	assert.Empty(t, repo.events, "a no-op run must not write to the database")
}

func TestRollbackNeverBaselines(t *testing.T) {
	t.Parallel()

	repo := &confirmationRepo{
		revisions: []*domains.Migration{
			{Name: "0001_init"},
			{Name: "0002_extra"},
		},
		newer: []*domains.Migration{
			{Name: "0002_extra"},
		},
	}

	err := apply.New(
		apply.WithRepo(repo),
		apply.WithMigrationDir(confirmationDir(t)),
		apply.WithTag("v1.0.0"),
		apply.WithConfirmFunc(func(context.Context) bool { return true }),
		apply.WithLogger(discardApplyLogger()),
		apply.WithOutput(io.Discard),
	).Execute(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []string{"create", "rollback:0002_extra"}, repo.events)
}
