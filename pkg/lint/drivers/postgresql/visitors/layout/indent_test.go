package layout

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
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
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true, Level: slog.LevelDebug,
	}))

	ctx := context.Background()

	type args struct {
		ctx   context.Context
		input string
	}
	tests := []struct {
		name    string
		linter  *Indent
		args    args
		wantErr error
	}{
		{
			name:    "case two spaces wrong",
			linter:  NewIndent(map[string]any{"indent_unit": "space", "tab_space_size": 4}, logger),
			args:    args{ctx: ctx, input: testLayoutIndentTwoSpaces},
			wantErr: fmt.Errorf("expected indent of 4 spaces"),
		},
		{
			name:    "case two spaces correct",
			linter:  NewIndent(map[string]any{"indent_unit": "space", "tab_space_size": 2}, logger),
			args:    args{ctx: ctx, input: testLayoutIndentTwoSpaces},
			wantErr: nil,
		},
		{
			name:    "case tabs wrong",
			linter:  NewIndent(map[string]any{"indent_unit": "space", "tab_space_size": 4}, logger),
			args:    args{ctx: ctx, input: testLayoutIndentTabs},
			wantErr: fmt.Errorf("expected indent of 4 spaces"),
		},
		{
			name:    "case tabs",
			linter:  NewIndent(map[string]any{"indent_unit": "tab"}, logger),
			args:    args{ctx: ctx, input: testLayoutIndentTabs},
			wantErr: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.wantErr, tt.linter.Lint(tt.args.ctx, tt.args.input))
		})
	}
}
