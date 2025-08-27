package layout_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestLongLines_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}
	tests := []struct {
		name    string
		linter  *layout.LongLines
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "short_lines_ok",
			linter: layout.NewLongLines(),
			args: args{
				ctx: context.Background(),
				input: `SELECT a,
       b
FROM t;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "over_limit_fails_default_80",
			linter: layout.NewLongLines(),
			args: args{
				ctx: context.Background(),
				input: `SELECT some_really_long_identifier_name_that_exceeds_the_default_80_char_limit_beyond_any_doubt;
`,
			},
			wantErr: assert.Error,
		},
		{
			name: "custom_limit_120_under_ok",
			linter: layout.NewLongLines(layout.WithSettings(map[string]interface{}{
				"max_line_length": 120,
			})),
			args: args{
				ctx: context.Background(),
				input: `SELECT some_reasonably_long_identifier_that_is_under_one_hundred_and_twenty_chars_total;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name: "custom_limit_120_over_fails",
			linter: layout.NewLongLines(layout.WithSettings(map[string]interface{}{
				"max_line_length": 120,
			})),
			args: args{
				ctx: context.Background(),
				input: `SELECT this_line_is_purposefully_written_to_be_longer_than_one_hundred_and_twenty_characters_so_that_the_rule_trips_over_the_limit_and_reports_an_error;
`,
			},
			wantErr: assert.Error,
		},
		{
			name: "disabled_by_zero_max_ok",
			linter: layout.NewLongLines(layout.WithSettings(map[string]interface{}{
				"max_line_length": 0,
			})),
			args: args{
				ctx: context.Background(),
				input: `SELECT 12345678901234567890123456789012345678901234567890123456789012345678901234567890;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name: "long_comment_line_ignored_when_flag_set",
			linter: layout.NewLongLines(layout.WithSettings(map[string]interface{}{
				"ignore_comment_lines": true,
			})),
			args: args{
				ctx: context.Background(),
				input: `-- this is a very very very very very very very very very very very very very very long comment line exceeding eighty
SELECT 1;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "long_comment_line_not_ignored_by_default",
			linter: layout.NewLongLines(),
			args: args{
				ctx: context.Background(),
				input: `-- this is a very very very very very very very very very very very very very very long comment line exceeding eighty
SELECT 1;
`,
			},
			wantErr: assert.Error,
		},
		{
			name:   "code_plus_inline_comment_always_counts_and_fails",
			linter: layout.NewLongLines(),
			args: args{
				ctx: context.Background(),
				input: `SELECT a FROM some_really_long_table_name_that_exceeds_the_limit -- trailing comment stretches the line even more
`,
			},
			wantErr: assert.Error,
		},
		{
			name:   "comment_clause_not_ignored_by_default_fails",
			linter: layout.NewLongLines(),
			args: args{
				ctx: context.Background(),
				input: `COMMENT ON COLUMN foo.bar IS 'this is a very very very very very very very very very very very long column comment';
`,
			},
			wantErr: assert.Error,
		},
		{
			name:   "two_long_lines_two_violations_but_any_error_is_enough",
			linter: layout.NewLongLines(),
			args: args{
				ctx: context.Background(),
				input: `SELECT 12345678901234567890123456789012345678901234567890123456789012345678901234567890;
` +
					`SELECT 12345678901234567890123456789012345678901234567890123456789012345678901234567890;
`,
			},
			wantErr: assert.Error,
		},
		{
			name:   "unicode_over_limit_fails",
			linter: layout.NewLongLines(),
			args: args{
				ctx:   context.Background(),
				input: "SELECT '" + strings.Repeat("Ж", 90) + "';\n",
			},
			wantErr: assert.Error,
		},
		{
			name:   "crlf_long_line_fails",
			linter: layout.NewLongLines(),
			args: args{
				ctx:   context.Background(),
				input: "SELECT 12345678901234567890123456789012345678901234567890123456789012345678901;\r\n",
			},
			wantErr: assert.Error,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.wantErr(t, tt.linter.Lint(tt.args.ctx, tt.args.input), fmt.Sprintf("Lint(%v, %v)", tt.args.ctx, tt.args.input))
		})
	}
}
