package layout

import (
	"context"
	"errors"
	"log/slog"
	"strings"
)

var ErrMissingNewline = errors.New("files must end with a single trailing newline")

type EndOfFile struct {
	opts options
}

func NewEndOfFile(opts ...Option) *EndOfFile {
	eof := &EndOfFile{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&eof.opts)
	}

	return eof
}

func (i *EndOfFile) Lint(ctx context.Context, input string) error {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	switch {
	case
		strings.HasSuffix(input, "\n"),
		strings.HasSuffix(input, "\r\n"),
		strings.HasSuffix(input, "\r"):
		return nil
	}

	return ErrMissingNewline
}
