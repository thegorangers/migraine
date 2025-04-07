package layout

import (
	"context"
)

type LongLines struct {
	opts options
}

func NewLongLines(opts ...Option) *LongLines {
	ll := &LongLines{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&ll.opts)
	}

	return ll
}

func (i *LongLines) Lint(ctx context.Context, input string) error {
	panic("implement me")
}
