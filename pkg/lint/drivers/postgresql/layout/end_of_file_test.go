package layout_test

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	layout2 "github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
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
		input string
	}

	//nolint:exhaustruct
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true, Level: slog.LevelDebug,
	}))

	ctx := context.Background()

	tests := []struct {
		name    string
		linter  *layout2.EndOfFile
		args    args
		wantErr error
	}{
		{
			name:   "create table without new line",
			linter: layout2.NewEndOfFile(layout2.WithLogger(logger)),
			args: args{
				input: testLayoutEndOfFile,
			},
			wantErr: layout2.ErrMissingNewline,
		},
		{
			name:   "create table with new line",
			linter: layout2.NewEndOfFile(layout2.WithLogger(logger)),
			args: args{
				input: testLayoutEndOfFile + "\n",
			},
			wantErr: nil,
		},
		{
			name:   "empty string",
			linter: layout2.NewEndOfFile(layout2.WithLogger(logger)),
			args: args{
				input: "",
			},
			wantErr: layout2.ErrMissingNewline,
		},
		{
			name:   "empty string with new line (*nix)",
			linter: layout2.NewEndOfFile(layout2.WithLogger(logger)),
			args: args{
				input: "\n",
			},
			wantErr: nil,
		},
		{
			name:   "empty string with new line (windows)",
			linter: layout2.NewEndOfFile(layout2.WithLogger(logger)),
			args: args{
				input: "\r\n",
			},
			wantErr: nil,
		},
		{
			name:   "empty string with new line (old mac os)",
			linter: layout2.NewEndOfFile(layout2.WithLogger(logger)),
			args: args{
				input: "\r",
			},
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
