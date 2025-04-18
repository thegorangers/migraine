package layout

import (
	"context"
)

type CTENewline struct {
	opts options
}

func NewCTENewline(opts ...Option) *CTENewline {
	cte := &CTENewline{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&cte.opts)
	}

	return cte
}

func (i *CTENewline) Lint(ctx context.Context, input string) error {
	panic("implement me")
}
