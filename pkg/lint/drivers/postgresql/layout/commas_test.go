package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestCommas_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}
	tests := []struct {
		name    string
		linter  *layout.Commas
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name: "success leading commas",
			linter: layout.NewCommas(layout.WithSettings(map[string]interface{}{
				"line_position": "leading",
			})),
			args: args{
				ctx: context.Background(),
				input: `SELECT
    a
    , b
    , c
FROM foo;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "success default",
			linter: layout.NewCommas(),
			args: args{
				ctx: context.Background(),
				input: `SELECT
    a,
    b,
    c
FROM foo;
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
