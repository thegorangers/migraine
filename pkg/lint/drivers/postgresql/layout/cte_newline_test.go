package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestCTENewline_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}
	tests := []struct {
		name    string
		linter  *layout.CTENewline
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "error no blank line",
			linter: layout.NewCTENewline(),
			args: args{
				ctx: context.Background(),
				input: `WITH plop AS (
    SELECT * FROM foo
)
SELECT a FROM plop
`,
			},
			wantErr: func(t assert.TestingT, err error, i ...interface{}) bool {
				return assert.ErrorContains(t, err, layout.ErrBlankLineAfterCTE.Error(), i...)
			},
		},
		{
			name:   "error no blank line after two CTE",
			linter: layout.NewCTENewline(),
			args: args{
				ctx: context.Background(),
				input: `WITH plop AS (
    SELECT * FROM foo
), glop AS (
    SELECT * FROM bar
)
SELECT a FROM plop
JOIN glop ON plop.id == glop.glop_id
`,
			},
			wantErr: func(t assert.TestingT, err error, i ...interface{}) bool {
				return assert.ErrorContains(t, err, layout.ErrBlankLineAfterCTE.Error(), i...)
			},
		},
		{
			name:   "correct",
			linter: layout.NewCTENewline(),
			args: args{
				ctx: context.Background(),
				input: `WITH plop AS (
    SELECT * FROM foo
), glop AS (
    SELECT * FROM bar
)

SELECT a FROM plop
JOIN glop ON plop.id == glop.glop_id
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
