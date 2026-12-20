package integrity_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/integrity"
)

// A severity that is not one of the three known values must be rejected, not
// carried around. An unrecognised value compares equal to neither "error" nor
// "ignore", so it would render findings and then let the run exit 0 — the gate
// silently off, which is exactly the failure this check exists to prevent.
func TestParseSeverity(t *testing.T) {
	t.Parallel()

	t.Run("known values", func(t *testing.T) {
		t.Parallel()

		for raw, want := range map[string]integrity.Severity{
			"error":  integrity.SeverityError,
			"warn":   integrity.SeverityWarn,
			"ignore": integrity.SeverityIgnore,
		} {
			got, err := integrity.ParseSeverity(raw)
			require.NoError(t, err)
			require.Equal(t, want, got)
		}
	})

	t.Run("a typo is an error, not a silent downgrade", func(t *testing.T) {
		t.Parallel()

		for _, raw := range []string{"errror", "warm", "ERROR", "", "off"} {
			_, err := integrity.ParseSeverity(raw)
			require.Error(t, err, "%q must not be accepted", raw)
		}
	})
}

// TestApplyPolicyDiffersWhereThePodCannotFix. Apply runs inside a pod whose
// migration directory is an EmptyDir unpacked from a ConfigMap. The fmt step
// has already run before that artifact was built, so anything that makes the
// catalogue unfinished or wrong stops the deploy; only findings unrelated to
// forward integrity still warn.
func TestApplyPolicy(t *testing.T) {
	t.Parallel()

	p := integrity.ApplyPolicy()

	t.Run("a changed file with a stale hash still stops the deploy", func(t *testing.T) {
		t.Parallel()
		require.Equal(t, integrity.SeverityError, p.Severity(integrity.KindHashMismatch))
	})

	t.Run("an unfilled hash stops the deploy", func(t *testing.T) {
		t.Parallel()
		// fmt fills hashes before the production artifact is built; an unfilled
		// hash in the pod means an unfinished catalogue was shipped.
		require.Equal(t, integrity.SeverityError, p.Severity(integrity.KindUnknownHash))
	})

	t.Run("a file with no entry and an entry with no file still stop it", func(t *testing.T) {
		t.Parallel()
		// The alternative to stopping is silently not applying a migration.
		require.Equal(t, integrity.SeverityError, p.Severity(integrity.KindOrphanFile))
		require.Equal(t, integrity.SeverityError, p.Severity(integrity.KindMissingFile))
		require.Equal(t, integrity.SeverityError, p.Severity(integrity.KindDuplicateName))
	})

	t.Run("a rollback that cannot be replayed only warns", func(t *testing.T) {
		t.Parallel()
		// It says nothing about whether this migration can be applied, and the
		// deploy cannot fix it. lint keeps it an error, where there is time.
		require.Equal(t, integrity.SeverityWarn, p.Severity(integrity.KindUnsafeRollbackReplay))
		require.Equal(t, integrity.SeverityError,
			integrity.DefaultPolicy().Severity(integrity.KindUnsafeRollbackReplay))
	})
}
