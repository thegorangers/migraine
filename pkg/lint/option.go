package lint

import (
	"context"

	"github.com/spf13/afero"

	"github.com/thegorangers/migraine/pkg/lint/checker"
)

type Checker interface {
	Check(ctx context.Context, input string) error
}

type Option interface {
	apply(*options) error
}

type optionFunc func(*options) error

func (f optionFunc) apply(o *options) error {
	return f(o)
}

type options struct {
	dir     string
	fs      afero.Fs
	checker Checker
}

func defaultOptions() (options, error) {
	ch, err := checker.NewChecker(checker.WithLinters(map[string]map[string]any{
		"layout.indent": nil,
	}))
	if err != nil {
		return options{}, err
	}

	return options{
		dir:     "migrations",
		fs:      afero.NewOsFs(),
		checker: ch,
	}, nil
}

func WithDirectory(dir string) Option {
	return optionFunc(func(o *options) error {
		o.dir = dir

		return nil
	})
}

func WithFileSystem(fs afero.Fs) Option {
	return optionFunc(func(o *options) error {
		o.fs = fs

		return nil
	})
}
