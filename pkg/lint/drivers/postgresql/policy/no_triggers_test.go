package policy

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoTriggers(t *testing.T) {
	cases := []struct {
		file       string
		wantPass   bool
		wantSubstr string
	}{
		{"plain_create_table.sql", true, ""},
		{"create_trigger.sql", false, "CREATE TRIGGER forbidden"},
		{"create_constraint_trigger.sql", false, "CREATE TRIGGER forbidden"},
	}

	rule := NewNoTriggers()
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata/no_triggers", tc.file))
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
