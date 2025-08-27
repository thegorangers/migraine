package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestKeywordNewline_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}
	tests := []struct {
		name    string
		linter  *layout.KeywordNewline
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "bad, keyword are not at the beginning of or alone on the line",
			linter: layout.NewKeywordNewline(),
			args: args{
				ctx:   context.Background(),
				input: `SELECT 'a' AS col FROM tab WHERE x = 4 ORDER BY y LIMIT 5`,
			},
			wantErr: ErrorWrap(layout.ErrKeywordNewLine),
		},
		{
			name:   "good, each keyword is at the beginning of the line",
			linter: layout.NewKeywordNewline(),
			args: args{
				ctx: context.Background(),
				input: `SELECT 'a' AS col
FROM tab
WHERE x = 4
ORDER BY y
LIMIT 5
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "good, each keyword is at the beginning of the line with new line",
			linter: layout.NewKeywordNewline(),
			args: args{
				ctx: context.Background(),
				input: `SELECT 'a' AS col
FROM
    tab
WHERE
    x = 4
ORDER BY
    y
LIMIT
    5
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "good, SELECT inside WITH",
			linter: layout.NewKeywordNewline(),
			args: args{
				ctx: context.Background(),
				input: `WITH zoo AS (
    SELECT a 
	FROM foo
);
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
