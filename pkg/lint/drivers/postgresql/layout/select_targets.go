package layout

import (
	"context"
)

type SelectTargets struct {
	opts options
}

func NewSelectTargets(opts ...Option) *SelectTargets {
	st := &SelectTargets{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&st.opts)
	}

	return st
}

func (i *SelectTargets) Lint(ctx context.Context, input string) error {
	panic("implement me")
}
