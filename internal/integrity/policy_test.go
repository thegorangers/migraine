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
