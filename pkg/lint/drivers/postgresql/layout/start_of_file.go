package layout

import (
	"context"
)

type StartOfFile struct {
	opts options
}

func NewStartOfFile(opts ...Option) *StartOfFile {
	sof := &StartOfFile{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&sof.opts)
	}

	return sof
}

func (i *StartOfFile) Lint(ctx context.Context, input string) error {
	panic("implement me")
}
