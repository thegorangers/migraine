package sqltext_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/sqltext"
)

// A rollback that cannot run in a transaction cannot be made atomic with its
// bookkeeping, so it has to survive being replayed. Existence guards are what
// make replaying safe.
func TestUnguardedStatements(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sql  string
		want []string
	}{
		{
			name: "guarded drop",
			sql:  "DROP INDEX CONCURRENTLY IF EXISTS idx;\n",
			want: nil,
		},
		{
			name: "guarded create",
			sql:  "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx ON t (id);\n",
			want: nil,
		},
		{
			name: "unguarded drop",
			sql:  "DROP INDEX CONCURRENTLY idx;\n",
			want: []string{"DROP"},
		},
		{
			name: "unguarded create",
			sql:  "CREATE INDEX CONCURRENTLY idx ON t (id);\n",
			want: []string{"CREATE"},
		},
		{
			name: "one guarded, one not",
			sql:  "DROP INDEX CONCURRENTLY IF EXISTS a;\nDROP INDEX CONCURRENTLY b;\n",
			want: []string{"DROP"},
		},
		{
			name: "a guard belonging to the previous statement does not cover the next",
			sql:  "DROP TABLE IF EXISTS a;\nDROP TABLE b;\n",
			want: []string{"DROP"},
		},
		{
			name: "statements needing no guard are ignored",
			sql:  "INSERT INTO t(id) VALUES (1);\nUPDATE t SET id = 2;\n",
			want: nil,
		},
		{
			name: "empty",
			sql:  "",
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, sqltext.UnguardedStatements(tt.sql))
		})
	}
}
