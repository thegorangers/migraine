package policy_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/policy"
)

func TestNoStoredRoutines(t *testing.T) {
	t.Parallel()

	cases := []struct {
		file       string
		wantPass   bool
		wantSubstr string
	}{
		{"plain_create_table.sql", true, ""},
		{"create_function.sql", false, "CREATE FUNCTION / PROCEDURE forbidden"},
		{"create_function_with_dml_body.sql", false, "CREATE FUNCTION / PROCEDURE forbidden"},
		{"create_function_returns_trigger.sql", false, "CREATE FUNCTION / PROCEDURE forbidden"},
	}

	rule := policy.NewNoStoredRoutines()

	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			t.Parallel()

			data, err := os.ReadFile(filepath.Join("testdata/no_stored_routines", tc.file))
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
