package layout

import (
	"context"
)

type SelectModifiers struct {
	opts options
}

func NewSelectModifiers(opts ...Option) *SelectModifiers {
	sm := &SelectModifiers{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&sm.opts)
	}

	return sm
}

func (i *SelectModifiers) Lint(ctx context.Context, input string) error {
	panic("implement me")
}
