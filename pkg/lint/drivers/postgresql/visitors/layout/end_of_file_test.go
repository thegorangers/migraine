package layout

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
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
	type args struct {
		ctx   context.Context
		input string
	}

	linter := NewEndOfFile(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true, Level: slog.LevelError,
	})))

	ctx := context.Background()

	tests := []struct {
		name    string
		args    args
		wantErr error
	}{
		{
			name: "create table without new line",
			args: args{
				ctx:   ctx,
				input: testLayoutEndOfFile,
			},
			wantErr: ErrMissingNewline,
		},
		{
			name: "create table with new line",
			args: args{
				ctx:   ctx,
				input: testLayoutEndOfFile + "\n",
			},
			wantErr: nil,
		},
		{
			name: "empty string",
			args: args{
				ctx: ctx,
			},
			wantErr: ErrMissingNewline,
		},
		{
			name: "empty string with new line (*nix)",
			args: args{
				ctx:   ctx,
				input: "\n",
			},
			wantErr: nil,
		},
		{
			name: "empty string with new line (windows)",
			args: args{
				ctx:   ctx,
				input: "\r\n",
			},
			wantErr: nil,
		},
		{
			name: "empty string with new line (old mac os)",
			args: args{
				ctx:   ctx,
				input: "\r",
			},
			wantErr: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.wantErr, linter.Lint(tt.args.ctx, tt.args.input))
		})
	}
}
