package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestSpacing_Lint(t *testing.T) {
	t.Skip() // TODO на время рефакторингша
	t.Parallel()

	const (
		goodQuery = `SELECT
    a, b(c) as d
FROM foo
JOIN bar USING (a)`
		badQuery = `SELECT
    a,        b(c) as d  
FROM foo    
JOIN bar USING(a)`
	)

	type args struct {
		ctx   context.Context
		input string
	}
	tests := []struct {
		name    string
		linter  *layout.Spacing
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "no error",
			linter: layout.NewSpacing(),
			args: args{
				ctx:   context.Background(),
				input: goodQuery,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "multiple errors",
			linter: layout.NewSpacing(),
			args: args{
				ctx:   context.Background(),
				input: badQuery,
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
