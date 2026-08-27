package downsource_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/downsource"
)

func historyDir(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	for rel, content := range files {
		full := filepath.Join(dir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}

	return dir
}

const dropA = "DROP TABLE a;\n"

// The archived catalogue keeps migrations under version subdirectories, the
// way create --folder writes them, so the lookup has to descend.
func TestResolve_FindsFileInVersionSubdirectory(t *testing.T) {
	t.Parallel()

	dir := historyDir(t, map[string]string{"v0.1.0/0001_a.down.sql": dropA})

	got, err := downsource.Resolve(dir, "0001_a", "SNAPSHOT")

	require.NoError(t, err)
	require.Equal(t, dropA, got.SQL)
	require.Equal(t, downsource.OriginHistory, got.Origin)
}

// Without an archive the snapshot recorded at apply time is what is left.
func TestResolve_FallsBackToSnapshot(t *testing.T) {
	t.Parallel()

	got, err := downsource.Resolve(historyDir(t, nil), "0001_a", dropA)

	require.NoError(t, err)
	require.Equal(t, dropA, got.SQL)
	require.Equal(t, downsource.OriginSnapshot, got.Origin)
}

// A path that does not exist is the ordinary case outside the cluster: no
// history was mounted, so the snapshot answers.
func TestResolve_MissingHistoryDirIsNotAnError(t *testing.T) {
	t.Parallel()

	got, err := downsource.Resolve(filepath.Join(t.TempDir(), "absent"), "0001_a", dropA)

	require.NoError(t, err)
	require.Equal(t, downsource.OriginSnapshot, got.Origin)
}

// A rollback that contains no statements is "not written", whichever source
// it came from. Executing it would retire the revision and report success
// with the schema untouched.
func TestResolve_RejectsStatementlessSQLFromEitherSource(t *testing.T) {
	t.Parallel()

	t.Run("from history", func(t *testing.T) {
		t.Parallel()

		dir := historyDir(t, map[string]string{"v1/0001_a.down.sql": "-- SQL migration goes here\n"})

		_, err := downsource.Resolve(dir, "0001_a", dropA)
		require.Error(t, err)
		require.Contains(t, err.Error(), "no statements")
	})

	t.Run("from snapshot", func(t *testing.T) {
		t.Parallel()

		_, err := downsource.Resolve(historyDir(t, nil), "0001_a", "/* nothing */\n")
		require.Error(t, err)
		require.Contains(t, err.Error(), "no statements")
	})
}

func TestResolve_NoSourceAtAll(t *testing.T) {
	t.Parallel()

	_, err := downsource.Resolve(historyDir(t, nil), "0001_a", "")

	require.Error(t, err)
	require.Contains(t, err.Error(), "0001_a")
}

// A catalogue that was pruned covers some revisions and not others. Rolling
// part of the set back from reviewed files and part from frozen snapshots,
// silently, is the same "half done" the apply path refuses elsewhere.
func TestResolveAll_RefusesToMixSources(t *testing.T) {
	t.Parallel()

	dir := historyDir(t, map[string]string{"v1/0002_b.down.sql": "DROP TABLE b;\n"})

	_, err := downsource.ResolveAll(dir, []downsource.Request{
		{Name: "0001_a", Snapshot: dropA},           // only a snapshot
		{Name: "0002_b", Snapshot: "DROP TABLE b;"}, // in history
	}, false)

	require.Error(t, err)
	require.Contains(t, err.Error(), "0001_a", "the error must name what the archive does not cover")
}

func TestResolveAll_AllowsMixingWhenAsked(t *testing.T) {
	t.Parallel()

	dir := historyDir(t, map[string]string{"v1/0002_b.down.sql": "DROP TABLE b;\n"})

	got, err := downsource.ResolveAll(dir, []downsource.Request{
		{Name: "0001_a", Snapshot: dropA},
		{Name: "0002_b", Snapshot: "DROP TABLE b;"},
	}, true)

	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, downsource.OriginSnapshot, got["0001_a"].Origin)
	require.Equal(t, downsource.OriginHistory, got["0002_b"].Origin)
}

func TestResolveAll_UniformSourcesAreFine(t *testing.T) {
	t.Parallel()

	dir := historyDir(t, map[string]string{
		"v1/0001_a.down.sql": dropA,
		"v1/0002_b.down.sql": "DROP TABLE b;\n",
	})

	got, err := downsource.ResolveAll(dir, []downsource.Request{
		{Name: "0001_a", Snapshot: "stale"},
		{Name: "0002_b", Snapshot: "stale"},
	}, false)

	require.NoError(t, err)
	require.Equal(t, downsource.OriginHistory, got["0001_a"].Origin)
	require.Equal(t, dropA, got["0001_a"].SQL, "the file wins over the snapshot")
}

// Falling back is fine; falling back for an unexpected reason without saying
// so is not. "No archive mounted" and "the archive is there but its file could
// not be read" both end at the snapshot, and only one of them is the
// documented path — so the second has to arrive with an explanation the caller
// can log.
func TestResolve_UnreadableHistoryFileExplainsItself(t *testing.T) {
	t.Parallel()

	dir := historyDir(t, map[string]string{"v1/0001_a.down.sql": dropA})

	// Make the file unreadable while leaving it in place, so the lookup finds
	// it and then cannot use it. Root ignores the mode bits, and CI here runs
	// in a container as root, so the test would otherwise go red for a reason
	// unrelated to the code.
	if os.Geteuid() == 0 {
		t.Skip("running as root: file modes do not restrict reads")
	}

	require.NoError(t, os.Chmod(filepath.Join(dir, "v1", "0001_a.down.sql"), 0o000))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "v1", "0001_a.down.sql"), 0o600) })

	got, err := downsource.Resolve(dir, "0001_a", dropA)

	require.NoError(t, err, "an unusable archive still falls back rather than failing a rollback")
	require.Equal(t, downsource.OriginSnapshot, got.Origin)
	require.NotEmpty(t, got.Note, "the reason for not using the archive must reach the caller")
	require.Contains(t, got.Note, "0001_a")
}

// The ordinary fallback — nothing mounted — needs no explanation.
func TestResolve_MissingHistorySaysNothingExtra(t *testing.T) {
	t.Parallel()

	got, err := downsource.Resolve(filepath.Join(t.TempDir(), "absent"), "0001_a", dropA)

	require.NoError(t, err)
	require.Equal(t, downsource.OriginSnapshot, got.Origin)
	require.Empty(t, got.Note)
}

// A rollback with no archive at all is the ordinary case before the operator
// ships history, and it must not be mistaken for a partly covered archive.
// The whole set coming from the snapshot is uniform, not mixed.
func TestResolveAll_AllFromSnapshotIsNotMixing(t *testing.T) {
	t.Parallel()

	got, err := downsource.ResolveAll(historyDir(t, nil), []downsource.Request{
		{Name: "0001_a", Snapshot: dropA},
		{Name: "0002_b", Snapshot: "DROP TABLE b;"},
	}, false)

	require.NoError(t, err, "no archive is not the same thing as half an archive")
	require.Equal(t, downsource.OriginSnapshot, got["0001_a"].Origin)
	require.Equal(t, downsource.OriginSnapshot, got["0002_b"].Origin)
}
