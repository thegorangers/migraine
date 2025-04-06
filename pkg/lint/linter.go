package lint

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/afero"
)

type Linter struct {
	opts options
}

func NewLinter(opts ...Option) *Linter {
	l := &Linter{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&l.opts)
	}

	return l
}

func (l *Linter) Lint(ctx context.Context) error {
	return afero.Walk(l.opts.fs, l.opts.dir, l.lintContext(ctx))
}

func (l *Linter) lintContext(ctx context.Context) filepath.WalkFunc {
	const driverName = "postgresql" // TODO добавить динамики

	return func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() {
			if filepath.Ext(info.Name()) == ".sql" {
				file, _err := afero.ReadFile(l.opts.fs, path)
				if _err != nil {
					return _err
				}

				if driver, ok := l.opts.drivers[driverName]; ok {
					return driver.Lint(ctx, string(file))
				}

				return fmt.Errorf("driver %s is not implemented or configured", driverName)
			}
		}

		return nil
	}
}
