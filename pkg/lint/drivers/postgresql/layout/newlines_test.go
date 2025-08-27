package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestNewlines_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}
	tests := []struct {
		name    string
		linter  *layout.Newlines
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "good. no newline inside statements",
			linter: layout.NewNewlines(),
			args: args{
				ctx: context.Background(),
				input: `SELECT 'a' AS col
FROM tab
WHERE x = 4
ORDER BY y
LIMIT 5
;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "good. 1 newline inside statements",
			linter: layout.NewNewlines(),
			args: args{
				ctx: context.Background(),
				input: `SELECT 'a' AS col
FROM tab

WHERE x = 4
ORDER BY y
LIMIT 5
;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name: "good. 2 newline inside statements",
			linter: layout.NewNewlines(layout.WithSettings(map[string]interface{}{
				"maximum_empty_lines_inside_statements": 2,
			})),
			args: args{
				ctx: context.Background(),
				input: `SELECT 'a' AS col
FROM tab


WHERE x = 4
ORDER BY y
LIMIT 5
;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "bad. 2 newline inside statements",
			linter: layout.NewNewlines(),
			args: args{
				ctx: context.Background(),
				input: `SELECT 'a' AS col


FROM tab

WHERE x = 4
ORDER BY y
LIMIT 5
;
`,
			},
			wantErr: ErrorWrap(layout.ErrTooManyBlankLines),
		},
		{
			name:   "good, 2 newline between statements",
			linter: layout.NewNewlines(),
			args: args{
				ctx: context.Background(),
				input: `SELECT 'a' AS col
FROM tab
WHERE x = 4
ORDER BY y
LIMIT 5
;


SELECT 'a' AS col
FROM tab
WHERE x = 4
ORDER BY y
LIMIT 5

`,
			},
			wantErr: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.wantErr(t, tt.linter.Lint(tt.args.ctx, tt.args.input), fmt.Sprintf("Lint(%v, %v)", tt.args.ctx, tt.args.input))
		})
	}
}
