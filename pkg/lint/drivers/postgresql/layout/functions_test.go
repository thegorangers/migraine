package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestFunctions_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}
	tests := []struct {
		name    string
		linter  *layout.Functions
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "no error",
			linter: layout.NewFunctions(),
			args: args{
				ctx:   context.Background(),
				input: "SELECT count(*) FROM table",
			},
			wantErr: assert.NoError,
		},
		{
			name:   "error",
			linter: layout.NewFunctions(),
			args: args{
				ctx:   context.Background(),
				input: "SELECT count (*) FROM table",
			},
			wantErr: func(t assert.TestingT, err error, i ...interface{}) bool {
				return assert.ErrorContains(t, err, layout.ErrHasSpaceAfterFunction.Error(), i...)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.wantErr(t, tt.linter.Lint(tt.args.ctx, tt.args.input), fmt.Sprintf("Lint(%v, %v)", tt.args.ctx, tt.args.input))
		})
	}
}
