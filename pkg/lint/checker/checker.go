package checker

import (
	"context"
	"errors"

	"github.com/antlr4-go/antlr/v4"
	"golang.org/x/sync/errgroup"

	"github.com/thegorangers/migraine/pkg/lint/checker/linters"
	"github.com/thegorangers/migraine/pkg/lint/checker/locator"
)

type ExecuteLint func(walker Walker, settings map[string]any) Linter

type Walker interface {
	Walk(listener antlr.ParseTreeListener, t antlr.Tree)
}

type Linter interface {
	Lint(ctx context.Context, input string) error
}

type Checker struct {
	opts  options
	store *locator.Locator[string, Linter]
}

func NewChecker(opts ...Option) (*Checker, error) {
	c := &Checker{
		opts:  defaultOptions(),
		store: locator.NewLocator[string, Linter](),
	}

	var err error
	for _, opt := range opts {
		err = errors.Join(err, opt.apply(&c.opts))
	}
	if err != nil {
		return nil, err
	}

	c.opts.linters.Range(func(k string, v map[string]any) bool {
		if _err := c.store.Register(k, linters.NewLayoutIndent(c.opts.walker, v)); _err != nil {
			err = errors.Join(err, _err)
		}

		return true
	})

	return c, err
}

func (c *Checker) Check(ctx context.Context, input string) error {
	var group *errgroup.Group
	group, ctx = errgroup.WithContext(ctx)

	//group.SetLimit(len(c.opts.linters)) // TODO

	c.store.Range(func(k string, v Linter) bool {
		group.Go(func() error {
			return v.Lint(ctx, input)
		})

		return true
	})

	return group.Wait()
}
