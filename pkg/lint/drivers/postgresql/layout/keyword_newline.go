package layout

import (
	"context"
)

type KeywordNewline struct {
	opts options
}

func NewKeywordNewline(opts ...Option) *KeywordNewline {
	kn := &KeywordNewline{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&kn.opts)
	}

	return kn
}

func (i *KeywordNewline) Lint(ctx context.Context, input string) error {
	panic("implement me")
}
