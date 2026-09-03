package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestSelectModifiers_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}

	tests := []struct {
		name    string
		linter  *layout.SelectModifiers
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "bad, DISTINCT on new line ",
			linter: layout.NewSelectModifiers(),
			args: args{
				ctx: context.Background(),
				input: `select
    distinct a,
    b
from x;
`,
			},
			wantErr: ErrorWrap(layout.ErrSelectModifierFormat),
		},
		{
			name:   "good, SELECT DISTINCT on single line ",
			linter: layout.NewSelectModifiers(),
			args: args{
				ctx: context.Background(),
				input: `select distinct
    a,
    b
from x;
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
