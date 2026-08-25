package sqltext_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/thegorangers/migraine/internal/sqltext"
)

// A down migration that carries no statements is "rollback not written", not
// "rollback ready". Telling the two apart is what stops a rollback from
// reporting success after executing a comment.
func TestHasStatements(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sql  string
		want bool
	}{
		{"empty", "", false},
		{"whitespace only", "   \n\t\n", false},
		{"line comment only", "-- SQL migration goes here\n", false},
		{"block comment only", "/* nothing here yet */\n", false},
		{"mixed comments only", "-- one\n/* two */\n-- three\n", false},
		{"a real statement", "DROP TABLE t;\n", true},
		{"statement after a comment", "-- undo\nDROP TABLE t;\n", true},

		// Below: text that defeats text-level comment stripping. Only the
		// nested-comment case changes the *answer* — verified by running a
		// regex stripper against these inputs. The literal cases are here
		// because a stripper mangles the SQL (it eats the DROP between the
		// two quoted markers), which is worth pinning even though enough
		// text survives for the emptiness answer to come out right.
		{
			name: "comment markers inside string literals",
			sql:  "SELECT '/*'; DROP TABLE t; SELECT '*/';\n",
			want: true,
		},
		{
			name: "line comment marker inside a string literal",
			sql:  "INSERT INTO t(note) VALUES ('-- not a comment');\n",
			want: true,
		},
		{
			name: "dollar quoted body containing comment markers",
			sql:  "DO $$ BEGIN PERFORM 1; /* still code */ END $$;\n",
			want: true,
		},
		{
			name: "tagged dollar quoting",
			sql:  "CREATE FUNCTION f() RETURNS int AS $tag$ SELECT 1; $tag$ LANGUAGE sql;\n",
			want: true,
		},
		{
			// PostgreSQL block comments nest: the first */ closes only the
			// inner one, so everything here is still a comment. A regex
			// stripper stops at that */ and calls the trailing text a
			// statement — this is the case that actually discriminates.
			name: "nested block comments",
			sql:  "/* outer /* inner */ still comment */\n",
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, sqltext.HasStatements(tt.sql))
		})
	}
}
