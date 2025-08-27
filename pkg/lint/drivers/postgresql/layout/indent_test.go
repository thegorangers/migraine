package layout_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

const testLayoutIndentTwoSpaces = `create table if not exists migraine_log (
  id varchar(128) primary key,
  name varchar(128) not null,
  checksum varchar(256) not null unique,
  version varchar(64) not null,
  created_at timestamptz not null default now(),
  deleted_at timestamptz not null default now()
);
`

const testLayoutIndentFourSpaces = `create table if not exists migraine_log (
    id varchar(128) primary key,
    name varchar(128) not null,
    checksum varchar(256) not null unique,
    version varchar(64) not null,
    created_at timestamptz not null default now(),
    deleted_at timestamptz not null default now()
);
`

const testLayoutIndentTabs = `create table if not exists migraine_log (
	id varchar(128) primary key,
	name varchar(128) not null,
	checksum varchar(256) not null unique,
	version varchar(64) not null,
	created_at timestamptz not null default now(),
	deleted_at timestamptz not null default now()
);
`

func TestIndent_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}

	tests := []struct {
		name    string
		linter  *layout.Indent
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name: "use two spaces wrong",
			linter: layout.NewIndent(layout.WithSettings(map[string]any{
				"indent_unit":    "space",
				"tab_space_size": 4,
			})),
			args:    args{ctx: context.Background(), input: testLayoutIndentTwoSpaces},
			wantErr: ErrorWrap(errors.New("expected indent of 4 spaces")),
		},
		{
			name: "use two spaces correct",
			linter: layout.NewIndent(layout.WithSettings(map[string]any{
				"indent_unit": "space", "tab_space_size": 2,
			})),
			args:    args{ctx: context.Background(), input: testLayoutIndentTwoSpaces},
			wantErr: assert.NoError,
		},
		{
			name: "use tabs wrong",
			linter: layout.NewIndent(layout.WithSettings(map[string]any{
				"indent_unit": "space", "tab_space_size": 4,
			})),
			args:    args{ctx: context.Background(), input: testLayoutIndentTabs},
			wantErr: ErrorWrap(errors.New("expected indent of 4 spaces")),
		},
		{
			name: "use four spaces correct",
			linter: layout.NewIndent(layout.WithSettings(map[string]any{
				"indent_unit": "space", "tab_space_size": 4,
			})),
			args:    args{ctx: context.Background(), input: testLayoutIndentFourSpaces},
			wantErr: assert.NoError,
		},
		{
			name:    "use tabs",
			linter:  layout.NewIndent(layout.WithSettings(map[string]any{"indent_unit": "tab"})),
			args:    args{ctx: context.Background(), input: testLayoutIndentTabs},
			wantErr: assert.NoError,
		},
		{
			name:   "multiline function",
			linter: layout.NewIndent(),
			args: args{
				ctx: context.Background(), input: `SELECT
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
		{
			name:   "multiline function incorrect",
			linter: layout.NewIndent(),
			args: args{
				ctx: context.Background(), input: `SELECT
    SUM(
        1 + SUM(
            2 + 3
        )
) AS col
FROM test_table;
`,
			},
			wantErr: ErrorWrap(errors.New("expected indent of 4 spaces")),
		},
		{
			name:   "multiline function single line",
			linter: layout.NewIndent(),
			args: args{
				ctx: context.Background(), input: `SELECT SUM(1 + SUM(2 + 3)) AS col
FROM test_table;
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "multiline function incorrect",
			linter: layout.NewIndent(),
			args: args{
				ctx: context.Background(), input: `SELECT
    SUM(
        1 + SUM(
        2 + 3
        )
    ) AS col
FROM test_table;
`,
			},
			wantErr: ErrorWrap(errors.New("expected indent of")),
		},
		{
			name:   "bad, indent of 3 spaces in FROM list",
			linter: layout.NewIndent(),
			args: args{
				ctx: context.Background(), input: `SELECT a
FROM
   foo;
`,
			},
			wantErr: ErrorWrap(errors.New("expected indent of")),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.wantErr(t, tt.linter.Lint(tt.args.ctx, tt.args.input), fmt.Sprintf("Lint(%v, %v)", tt.args.ctx, tt.args.input))
		})
	}
}
