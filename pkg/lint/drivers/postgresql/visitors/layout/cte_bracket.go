package layout

import (
	"context"
)

type CTEBracket struct {
	opts options
}

func NewCTEBracket(opts ...Option) *CTEBracket {
	cte := &CTEBracket{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&cte.opts)
	}

	return cte
}

func (i *CTEBracket) Lint(ctx context.Context, input string) error {
	panic("implement me")
}
