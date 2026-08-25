package sqltext_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/sqltext"
)

// Whether a migration can run inside a transaction is a property of the SQL,
// not an opinion recorded next to it. Deriving it means a rollback can decide
// correctly from the down_sql stored in the database, with no changelog.yml
// in reach.
func TestRequiresNoTransaction(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sql  string
		want bool
	}{
		{"plain ddl", "CREATE TABLE t (id int);\n", false},
		{"plain dml", "INSERT INTO t(id) VALUES (1);\n", false},
		{"empty", "", false},

		{
			name: "create index concurrently",
			sql:  "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx ON orders (buyer_id);\n",
			want: true,
		},
		{
			name: "drop index concurrently",
			sql:  "DROP INDEX CONCURRENTLY IF EXISTS idx;\n",
			want: true,
		},
		{
			name: "reindex concurrently",
			sql:  "REINDEX INDEX CONCURRENTLY idx;\n",
			want: true,
		},
		{"vacuum", "VACUUM ANALYZE orders;\n", true},
		{"create database", "CREATE DATABASE other;\n", true},
		{"drop database", "DROP DATABASE other;\n", true},
		{"create tablespace", "CREATE TABLESPACE ts LOCATION '/mnt/d';\n", true},
		{"alter system", "ALTER SYSTEM SET work_mem = '64MB';\n", true},

		{
			// One offending statement is enough: the whole file has to run
			// outside a transaction.
			name: "mixed, one statement offends",
			sql:  "CREATE TABLE t (id int);\nCREATE INDEX CONCURRENTLY idx ON t (id);\n",
			want: true,
		},

		// The word alone must not decide — it has to be a keyword token.
		{
			name: "concurrently inside a string literal",
			sql:  "INSERT INTO notes(body) VALUES ('run it CONCURRENTLY later');\n",
			want: false,
		},
		{
			name: "concurrently inside a comment",
			sql:  "-- build this CONCURRENTLY one day\nCREATE INDEX idx ON t (id);\n",
			want: false,
		},
		{
			// Unquoted, CONCURRENTLY is a keyword PostgreSQL will not accept
			// as a column name (verified against postgres:16). Quoted, it is
			// an ordinary identifier and must not decide anything.
			name: "concurrently as a quoted identifier",
			sql:  "CREATE TABLE t (\"concurrently\" int);\n",
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, sqltext.RequiresNoTransaction(tt.sql))
		})
	}
}
