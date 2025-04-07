package layout

import (
	"context"
)

type Functions struct {
	opts options
}

func NewFunctions(opts ...Option) *Functions {
	f := &Functions{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&f.opts)
	}

	return f
}

func (i *Functions) Lint(ctx context.Context, input string) error {
	panic("implement me")
}
