package domains_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/domains"
)

const concurrentIndex = "CREATE INDEX CONCURRENTLY idx ON t (id);\n"

// Transactionality is derived from the SQL that is about to run. The explicit
// `transactional:` block stays available for anything the detector does not
// know about, and wins when present.
func TestShouldUseTransactionFor(t *testing.T) {
	t.Parallel()

	t.Run("derived when nothing is declared", func(t *testing.T) {
		t.Parallel()

		//nolint:exhaustruct // the point is that Transactional is absent
		m := &domains.Migration{Name: "0003_idx"}

		require.False(t, m.ShouldUseTransactionForDownSQL(concurrentIndex),
			"CONCURRENTLY cannot run inside a transaction block")
		require.True(t, m.ShouldUseTransactionForDownSQL("CREATE TABLE t (id int);\n"),
			"ordinary DDL runs in a transaction")
	})

	t.Run("an explicit declaration overrides the derivation", func(t *testing.T) {
		t.Parallel()

		//nolint:exhaustruct
		m := &domains.Migration{
			Name:          "0003_idx",
			Transactional: &domains.TxConfig{Up: false, Down: false},
		}

		require.False(t, m.ShouldUseTransactionForDownSQL("CREATE TABLE t (id int);\n"),
			"a declared false must win over a derivation of true")
	})

	t.Run("empty sql falls back to the declaration", func(t *testing.T) {
		t.Parallel()

		//nolint:exhaustruct
		m := &domains.Migration{Name: "0001_a"}

		require.True(t, m.ShouldUseTransactionForDownSQL(""))
	})
}

// On the rollback path the migration is rebuilt from the database row, so it
// carries a name but no Transactional block — changelog.yml describes the
// release being rolled back to. A nil receiver is covered too, since nothing
// stops a caller from having no record at all.
func TestShouldUseTransactionForSQL_WithoutADeclaration(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct // Transactional absent on purpose
	fromDB := &domains.Migration{Name: "0003_idx"}

	require.False(t, fromDB.ShouldUseTransactionForDownSQL(concurrentIndex),
		"a rollback with no changelog entry must still detect CONCURRENTLY")
	require.True(t, fromDB.ShouldUseTransactionForDownSQL("DROP TABLE t;\n"))

	var missing *domains.Migration

	require.False(t, missing.ShouldUseTransactionForDownSQL(concurrentIndex))
}
