package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestSelectTargets_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}
	tests := []struct {
		name    string
		linter  *layout.SelectTargets
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "bad, two elements on single line",
			linter: layout.NewSelectTargets(),
			args: args{
				ctx: context.Background(),
				input: `
select a, b
from foo;
`,
			},
			wantErr: ErrorWrap(layout.ErrSelectTargetsNewline),
		},
		{
			name:   "bad, one elements on new line",
			linter: layout.NewSelectTargets(),
			args: args{
				ctx: context.Background(),
				input: `
select
    a
from foo;
`,
			},
			wantErr: ErrorWrap(layout.ErrSelectTargetsNewline),
		},
		{
			name:   "good, two elements on multiple lines",
			linter: layout.NewSelectTargets(),
			args: args{
				ctx: context.Background(),
				input: `
select
    a,
    b
from foo;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "good, one elements on single line",
			linter: layout.NewSelectTargets(),
			args: args{
				ctx: context.Background(),
				input: `
SELECT a
FROM foo;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "good, wildcard on single line",
			linter: layout.NewSelectTargets(),
			args: args{
				ctx: context.Background(),
				input: `
SELECT *
FROM foo;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name: "bad, wildcard on single line when use setting wildcard_policy",
			linter: layout.NewSelectTargets(layout.WithSettings(map[string]interface{}{
				"wildcard_policy": "multiple",
			})),
			args: args{
				ctx: context.Background(),
				input: `
SELECT *
FROM foo;
`,
			},
			wantErr: ErrorWrap(layout.ErrSelectTargetsNewline),
		},
		{
			name: "good, wildcard on new line when use setting wildcard_policy",
			linter: layout.NewSelectTargets(layout.WithSettings(map[string]interface{}{
				"wildcard_policy": "multiple",
			})),
			args: args{
				ctx: context.Background(),
				input: `
SELECT
    *
FROM foo;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "good, targets span multiple lines",
			linter: layout.NewSelectTargets(),
			args: args{
				ctx: context.Background(),
				input: `
SELECT
    SUM(
        1 + SUM(
            2 + 3
        )
    ) AS col
FROM test_table;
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
