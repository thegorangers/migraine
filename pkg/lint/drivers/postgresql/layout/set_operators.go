package layout

import (
	"context"
)

type SetOperators struct {
	opts options
}

func NewSetOperators(opts ...Option) *SetOperators {
	so := &SetOperators{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&so.opts)
	}

	return so
}

func (i *SetOperators) Lint(ctx context.Context, input string) error {
	panic("implement me")
}
