package layout

import (
	"context"
)

type Operators struct {
	opts options
}

func NewOperators(opts ...Option) *Operators {
	op := &Operators{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&op.opts)
	}

	return op
}

func (i *Operators) Lint(ctx context.Context, input string) error {
	panic("implement me")
}
