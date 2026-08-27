package localtochangelog_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/reconciler"
	"github.com/thegorangers/migraine/internal/reconciler/poviders/localtochangelog"
	"github.com/thegorangers/migraine/internal/reconciler/states/changelog"
	"github.com/thegorangers/migraine/internal/reconciler/states/local"
	"github.com/thegorangers/migraine/internal/utils"
)

const probeSQL = "CREATE TABLE probe (id int);\n"

func migrationDir(t *testing.T, recordedUp string) string {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "0001_probe.up.sql"), []byte(probeSQL), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "changelog.yml"), []byte(
		"revisions:\n  - name: 0001_probe\n    transactional:\n      up: false\n      down: false\n"+
			"    hash:\n      up: "+recordedUp+"\n      down: \"\"\n"), 0o600))

	return dir
}

func reconcile(t *testing.T, dir string) *reconciler.ReconcileResult {
	t.Helper()

	logger := slog.New(slog.DiscardHandler)

	r := localtochangelog.NewReconciler(
		localtochangelog.WithStateGetter(local.NewStateProvider(
			local.WithMigrationDir(dir), local.WithLogger(logger))),
		localtochangelog.WithStateWriter(changelog.NewStateProvider(
			changelog.WithMigrationDir(dir), changelog.WithChangelogFile("changelog.yml"),
			changelog.WithLogger(logger))),
		localtochangelog.WithMigrationDir(dir),
		localtochangelog.WithLogger(logger),
	)

	res, err := r.Reconcile(context.Background())
	require.NoError(t, err)

	return res
}

// A hash recorded as h2 describes the same file as one recorded as h1. Comparing
// the strings instead of verifying each against the file makes every h2 entry
// look modified — and this phase reacts to "modified" by replacing the whole
// revision with one rebuilt from disk, which has no transactional block. A
// migration declared non-transactional then runs inside a transaction and
// fails, which is how CREATE INDEX CONCURRENTLY breaks.
func TestReconcile_H2HashIsNotDrift(t *testing.T) {
	t.Parallel()

	dir := migrationDir(t, utils.CalcH2([]byte(probeSQL)))

	require.Empty(t, reconcile(t, dir).Actions,
		"a hash that verifies must not be reported as a change")
}

func TestReconcile_H1HashIsNotDrift(t *testing.T) {
	t.Parallel()

	dir := migrationDir(t, utils.CalcH1([]byte(probeSQL)))

	require.Empty(t, reconcile(t, dir).Actions,
		"a legacy hash that still verifies must not be reported as a change")
}

// Real drift is still reported.
func TestReconcile_ChangedFileIsDrift(t *testing.T) {
	t.Parallel()

	dir := migrationDir(t, utils.CalcH2([]byte("SOMETHING ELSE;\n")))

	require.NotEmpty(t, reconcile(t, dir).Actions)
}
