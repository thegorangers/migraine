package layout_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
)

const testLayoutEndOfFile = `
create table if not exists migraine_log (
    id varchar(128) primary key,
    name varchar(128) not null,
    checksum varchar(256) not null unique,
    version varchar(64) not null,
    created_at timestamptz not null default now(),
    deleted_at timestamptz not null default now()
);`

func TestEndOfFile_Lint(t *testing.T) {
	t.Parallel()

	type args struct {
		ctx   context.Context
		input string
	}

	//nolint:exhaustruct
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true, Level: slog.LevelDebug,
	}))

	tests := []struct {
		name    string
		linter  *layout.EndOfFile
		args    args
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name:   "create table without new line",
			linter: layout.NewEndOfFile(layout.WithLogger(logger)),
			args: args{
				ctx:   context.Background(),
				input: testLayoutEndOfFile,
			},
			wantErr: func(t assert.TestingT, err error, i ...interface{}) bool {
				slog.Default().Error(err.Error(), i...)
				return assert.ErrorContains(t, err, layout.ErrMissingNewline.Error(), i...)
			},
		},
		{
			name:   "create table with new line",
			linter: layout.NewEndOfFile(layout.WithLogger(logger)),
			args: args{
				ctx:   context.Background(),
				input: testLayoutEndOfFile + "\n",
			},
			wantErr: assert.NoError,
		},
		{
			name:   "empty string",
			linter: layout.NewEndOfFile(layout.WithLogger(logger)),
			args: args{
				ctx:   context.Background(),
				input: "",
			},
			wantErr: assert.NoError,
		},
		{
			name:   "empty string with new line",
			linter: layout.NewEndOfFile(layout.WithLogger(logger)),
			args: args{
				ctx: context.Background(),
				input: `
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "string with space and with new line",
			linter: layout.NewEndOfFile(layout.WithLogger(logger)),
			args: args{
				ctx: context.Background(),
				input: ` 
`,
			},
			wantErr: assert.NoError,
		},
		{
			name:   "string with space and without new line",
			linter: layout.NewEndOfFile(layout.WithLogger(logger)),
			args: args{
				ctx:   context.Background(),
				input: " ",
			},
			wantErr: func(t assert.TestingT, err error, i ...interface{}) bool {
				slog.Default().Error(err.Error(), i...)
				return assert.ErrorContains(t, err, layout.ErrMissingNewline.Error(), i...)
			},
		},
		{
			name:   "empty string with new line (*nix)",
			linter: layout.NewEndOfFile(layout.WithLogger(logger)),
			args: args{
				ctx:   context.Background(),
				input: "\n",
			},
			wantErr: assert.NoError,
		},
		{
			name:   "empty string with new line (windows)",
			linter: layout.NewEndOfFile(layout.WithLogger(logger)),
			args: args{
				ctx:   context.Background(),
				input: "\r\n",
			},
			wantErr: assert.NoError,
		},
		{
			name:   "empty string with new line (old mac os)",
			linter: layout.NewEndOfFile(layout.WithLogger(logger)),
			args: args{
				ctx:   context.Background(),
				input: "\r",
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
