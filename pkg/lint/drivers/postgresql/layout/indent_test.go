package layout_test

import (
	"context"
	"fmt"
	"log/slog"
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
				"indent_unit": "space", "tab_space_size": 4,
			})),
			args: args{ctx: context.Background(), input: testLayoutIndentTwoSpaces},
			wantErr: func(t assert.TestingT, err error, i ...interface{}) bool {
				return assert.ErrorContains(t, err, "expected indent of 4 spaces", i...)
			},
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
			args: args{ctx: context.Background(), input: testLayoutIndentTabs},
			wantErr: func(t assert.TestingT, err error, i ...interface{}) bool {
				return assert.ErrorContains(t, err, "expected indent of 4 spaces", i...)
			},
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
		// TODO Покрыть кейс в реализации
		{
			name:   "use spaces. line with `(` should not be indented",
			linter: layout.NewIndent(layout.WithSettings(map[string]any{"indent_unit": "space"})),
			args: args{
				ctx: context.Background(),
				input: `WITH zoo AS (
    SELECT a FROM foo
    )

SELECT * FROM zoo`,
			},
			wantErr: func(t assert.TestingT, err error, i ...interface{}) bool {
				slog.Default().Error(err.Error(), i...)
				return assert.ErrorContains(t, err, layout.ErrLineHasIndented.Error(), i...)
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
