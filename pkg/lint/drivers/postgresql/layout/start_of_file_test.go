package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestStartOfFile_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}

	tests := []struct {
		name    string
		linter  *layout.StartOfFile
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "bad, file starts with newline",
			linter: layout.NewStartOfFile(),
			args: args{
				ctx: context.Background(),
				input: `

SELECT a
FROM foo;
`,
			},
			wantErr: ErrorWrap(layout.ErrFileInitial),
		},
		{
			name:   "bad, file starts with whitespaces",
			linter: layout.NewStartOfFile(),
			args: args{
				ctx: context.Background(),
				input: `	SELECT a
FROM foo;
`,
			},
			wantErr: ErrorWrap(layout.ErrFileInitial),
		},
		{
			name:   "good, file starts with comment",
			linter: layout.NewStartOfFile(),
			args: args{
				ctx: context.Background(),
				input: `-- valid comment
SELECT a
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
