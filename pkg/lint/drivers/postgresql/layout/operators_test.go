package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestOperators_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}
	tests := []struct {
		name    string
		linter  *layout.Operators
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "good, single wildcard",
			linter: layout.NewOperators(),
			args: args{
				ctx: context.Background(),
				input: `SELECT *
FROM zoo
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "good, count(wildcard)",
			linter: layout.NewOperators(),
			args: args{
				ctx: context.Background(),
				input: `SELECT count(*)
FROM zoo
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "good, z.wildcard",
			linter: layout.NewOperators(),
			args: args{
				ctx: context.Background(),
				input: `SELECT z.*
FROM zoo AS z
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "good, a * b. leading default",
			linter: layout.NewOperators(),
			args: args{
				ctx: context.Background(),
				input: `SELECT 
    a
    * b
FROM zoo
`,
			},
			wantErr: assert.NoError,
		},
		{
			name: "good, a * b. trailing",
			linter: layout.NewOperators(layout.WithSettings(map[string]interface{}{
				"line_position": "trailing",
			})),
			args: args{
				ctx: context.Background(),
				input: `SELECT 
    a *
    b
FROM zoo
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
