package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestSetOperators_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}

	tests := []struct {
		name    string
		linter  *layout.SetOperators
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "bad, no line break before UNION",
			linter: layout.NewSetOperators(),
			args: args{
				ctx: context.Background(),
				input: `SELECT 'a' AS col UNION ALL
SELECT 'b' AS col;
`,
			},
			wantErr: ErrorWrap(layout.ErrSetOperatorFormatting),
		},
		{
			name:   "good, UNION on new line",
			linter: layout.NewSetOperators(),
			args: args{
				ctx: context.Background(),
				input: `SELECT 'a' AS col
UNION ALL
SELECT 'b' AS col;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "good, multi UNION on new line",
			linter: layout.NewSetOperators(),
			args: args{
				ctx: context.Background(),
				input: `SELECT 'a' AS col
UNION ALL
SELECT 'b' AS col
UNION DISTINCT
SELECT 'c' AS col;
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
