package lint

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/spf13/afero"
)

type Linter struct {
	opts options
}

func NewLinter(opts ...Option) (*Linter, error) {
	op, err := defaultOptions()
	if err != nil {
		return nil, err
	}

	l := &Linter{
		opts: op,
	}

	for _, opt := range opts {
		err = errors.Join(err, opt.apply(&l.opts))
	}

	return l, err
}

func (l *Linter) Lint(ctx context.Context) error {
	return afero.Walk(l.opts.fs, l.opts.dir, l.lintContext(ctx))
}

func (l *Linter) lintContext(ctx context.Context) filepath.WalkFunc {
	return func(path string, info os.FileInfo, err error) error {
		if !info.IsDir() {
			if filepath.Ext(info.Name()) == ".sql" {
				file, err := afero.ReadFile(l.opts.fs, path)
				if err != nil {
					return err
				}

				return l.opts.checker.Check(ctx, string(file))
			}
		}

		return nil
	}
}
