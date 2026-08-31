package policy_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/policy"
)

func TestNoDML(t *testing.T) {
	t.Parallel()

	cases := []struct {
		file       string
		wantPass   bool
		wantSubstr string
	}{
		{"plain_create_table.sql", true, ""},
		{"insert.sql", false, "INSERT forbidden"},
		{"update.sql", false, "UPDATE forbidden"},
		{"delete.sql", false, "DELETE forbidden"},
		{"merge.sql", false, "MERGE forbidden"},
		{"copy_from.sql", false, "COPY FROM forbidden"},
		{"copy_to.sql", true, ""},
		{"cte_insert.sql", false, "INSERT forbidden"},
		{"explain_insert.sql", false, "INSERT forbidden"},
		// Multi-statement: walker must visit each top-level stmt independently.
		{"mixed_ddl_and_dml.sql", false, "INSERT forbidden"},
		// False positive guard: lexer must classify keywords inside comments as comment tokens.
		{"comment_mentions_insert.sql", true, ""},
	}

	rule := policy.NewNoDML()

	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			t.Parallel()

			data, err := os.ReadFile(filepath.Join("testdata/no_dml", tc.file))
			if err != nil {
				t.Fatalf("read fixture: %v", err)
			}

			err = rule.Lint(context.Background(), string(data))
			if tc.wantPass {
				if err != nil {
					t.Errorf("expected pass, got: %v", err)
				}

				return
			}

			if err == nil {
				t.Fatalf("expected violation, got nil")
			}

			if !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Errorf("expected substring %q in error %q", tc.wantSubstr, err.Error())
			}
		})
	}
}
