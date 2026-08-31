package downsource_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/downsource"
)

// extractedArchive unpacks the archived catalogue the way the operator's init
// container does, and returns the directory migraine would be handed.
func extractedArchive(t *testing.T) string {
	t.Helper()

	dest := t.TempDir()

	payload, err := filepath.Abs(filepath.Join("testdata", "migrations.tar.b64"))
	require.NoError(t, err)

	out, err := exec.CommandContext(t.Context(), "sh", "-c", //nolint:gosec
		"base64 -d "+payload+" | tar -xf - -C "+dest).CombinedOutput()
	require.NoError(t, err, "extract: %s", out)

	return dest
}

// This is the half of a two-repository contract that lives here: what migraine
// makes of the directory the operator leaves at /work/history.
//
// The fixture is the payload a running release actually carries, and the
// migrations inside sit under a version subdirectory — which is why the lookup
// descends rather than listing one level.
//
// The defect this pins down shipped once: the operator mounted the archive
// unopened, so the directory held a single .b64 file. Nothing here failed,
// nothing there failed, and the rollback quietly used the copy recorded at
// apply time instead.
func TestResolve_ReadsWhatTheOperatorLeavesBehind(t *testing.T) {
	t.Parallel()

	dir := extractedArchive(t)

	got, err := downsource.Resolve(dir, "0001_init_devices_inbox", "DROP TABLE snapshot_would_run;")

	require.NoError(t, err)
	require.Equal(t, downsource.OriginHistory, got.Origin,
		"the archived file must win over the copy recorded at apply time")
	require.NotEmpty(t, got.SQL)
	require.NotContains(t, got.SQL, "snapshot_would_run")
}

// An archive that was mounted rather than unpacked leaves a directory with the
// tar in it and no migrations. That must read as "no history", not as an
// archive that happens to be empty of this migration.
func TestResolve_UnopenedArchiveIsNotHistory(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// G703: the path is built from a literal and t.TempDir(), not from input.
	payload, err := os.ReadFile(filepath.Join("testdata", "migrations.tar.b64"))
	require.NoError(t, err)
	// G703: dir is t.TempDir() and the name is a literal — no input reaches this path.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "migrations.tar.b64"), payload, 0o600)) //nolint:gosec

	got, err := downsource.Resolve(dir, "0001_init_devices_inbox", "DROP TABLE snapshot_would_run;")

	require.NoError(t, err)
	require.Equal(t, downsource.OriginSnapshot, got.Origin)
}
