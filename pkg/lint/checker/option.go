package checker

import (
	"errors"

	"github.com/antlr4-go/antlr/v4"

	"github.com/thegorangers/migraine/pkg/lint/checker/locator"
)

type Option interface {
	apply(*options) error
}

type optionFunc func(*options) error

func (f optionFunc) apply(o *options) error {
	return f(o)
}

type options struct {
	walker  Walker
	linters *locator.Locator[string, map[string]any]
}

func defaultOptions() options {
	return options{
		walker:  antlr.NewParseTreeWalker(),
		linters: locator.NewLocator[string, map[string]any](),
	}
}

func WithLinters(linters map[string]map[string]any) Option {
	return optionFunc(func(o *options) (err error) {
		for linter, settings := range linters {
			err = errors.Join(err, o.linters.Register(linter, settings))
		}

		return err
	})
}

func WithWalker(walker Walker) Option {
	return optionFunc(func(o *options) error {
		o.walker = walker

		return nil
	})
}
