package layout

import (
	"context"
)

type Commas struct {
	opts options
}

func NewCommas(opts ...Option) *Commas {
	c := &Commas{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&c.opts)
	}

	return c
}

func (i *Commas) Lint(ctx context.Context, input string) error {
	panic("implement me")
}
