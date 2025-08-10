package layout_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

func TestCTEBracket_Lint(t *testing.T) {
	t.Parallel()

	const (
		badQuery = `WITH zoo AS (
     SELECT a FROM foo)

 SELECT * FROM zoo`
		goodQuery = `WITH zoo AS (
    SELECT a FROM foo
)

SELECT * FROM zoo`
	)

	type args struct {
		ctx   context.Context
		input string
	}

	tests := []struct {
		name    string
		linter  *layout.CTEBracket
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "no error multiline",
			linter: layout.NewCTEBracket(),
			args: args{
				ctx: context.Background(),
				input: `WITH zoo AS (
    SELECT a FROM (
        SELECT b FROM (
            SELECT c FROM (
                SELECT d FROM foo
            )
        )
    )
)

SELECT * FROM zoo
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "no error",
			linter: layout.NewCTEBracket(),
			args: args{
				ctx:   context.Background(),
				input: goodQuery,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "error",
			linter: layout.NewCTEBracket(),
			args: args{
				ctx:   context.Background(),
				input: badQuery,
			},
			wantErr: assert.Error,
		},
		{
			name:   "multiple cte correct",
			linter: layout.NewCTEBracket(),
			args: args{
				ctx: context.Background(),
				input: `WITH hoo AS (
    SELECT y FROM foo
),

boo AS (
    SELECT b FROM hoo
)

SELECT
    hoo.y,
    boo.b
FROM hoo
INNER JOIN boo ON hoo.y = boo.b
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "multiple cte correct short",
			linter: layout.NewCTEBracket(),
			args: args{
				ctx: context.Background(),
				input: `WITH hoo AS (SELECT y FROM foo),

boo AS (SELECT b FROM hoo)

SELECT
    hoo.y,
    boo.b
FROM hoo
INNER JOIN boo ON hoo.y = boo.b
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "no cte correct",
			linter: layout.NewCTEBracket(),
			args: args{
				ctx: context.Background(),
				input: `select
    SUM(
        1 + SUM(
            2 + 3
        )
    ) as col
from test_table;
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
