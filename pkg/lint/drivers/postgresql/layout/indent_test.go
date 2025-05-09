package layout_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	layout2 "github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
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
	t.Parallel()

	type args struct {
		input string
	}

	//nolint:exhaustruct
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true, Level: slog.LevelDebug,
	}))

	ctx := context.Background()

	tests := []struct {
		name    string
		linter  *layout2.Indent
		args    args
		wantErr error
	}{
		{
			name: "use two spaces wrong",
			linter: layout2.NewIndent(layout2.WithSettings(map[string]any{
				"indent_unit": "space", "tab_space_size": 4,
			}), layout2.WithLogger(logger)),
			args:    args{input: testLayoutIndentTwoSpaces},
			wantErr: errors.New("expected indent of 4 spaces"),
		},
		{
			name: "use two spaces correct",
			linter: layout2.NewIndent(layout2.WithSettings(map[string]any{
				"indent_unit": "space", "tab_space_size": 2,
			}), layout2.WithLogger(logger)),
			args:    args{input: testLayoutIndentTwoSpaces},
			wantErr: nil,
		},
		{
			name: "use tabs wrong",
			linter: layout2.NewIndent(layout2.WithSettings(map[string]any{
				"indent_unit": "space", "tab_space_size": 4,
			}), layout2.WithLogger(logger)),
			args:    args{input: testLayoutIndentTabs},
			wantErr: errors.New("expected indent of 4 spaces"),
		},
		{
			name:    "use tabs",
			linter:  layout2.NewIndent(layout2.WithSettings(map[string]any{"indent_unit": "tab"}), layout2.WithLogger(logger)),
			args:    args{input: testLayoutIndentTabs},
			wantErr: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.wantErr, tt.linter.Lint(ctx, tt.args.input))
		})
	}
}
