package lint

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/afero"
	"go.uber.org/atomic"
)

type Linter struct {
	opts options

	err atomic.Error
}

func NewLinter(opts ...Option) *Linter {
	l := &Linter{
		opts: defaultOptions(),
		err:  atomic.Error{},
	}

	for _, opt := range opts {
		opt.apply(&l.opts)
	}

	return l
}

func (l *Linter) Lint(ctx context.Context) error {
	return errors.Join(afero.Walk(l.opts.fs, l.opts.dir, l.lintContext(ctx)), l.err.Load())
}

func (l *Linter) lintContext(ctx context.Context) filepath.WalkFunc {
	const driverName = "postgresql" // TODO: make driver name configurable

	fs := &afero.Afero{Fs: l.opts.fs}

	return func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() {
			if filepath.Ext(info.Name()) == ".sql" {
				data, _err := fs.ReadFile(path)
				if _err != nil {
					return _err
				}

				if driver, ok := l.opts.drivers[driverName]; ok {
					_dErr := driver.Lint(ctx, path, string(data))
					if _dErr != nil {
						l.err.Store(errors.Join(l.err.Load(), _dErr))
					}

					return nil
				}

				return fmt.Errorf("driver %s is not implemented or configured", driverName)
			}
		}

		return nil
	}
}
