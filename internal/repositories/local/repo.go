package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/thegorangers/migraine/internal/domains"
)

type ChangeLog struct {
	// fields
}

type Chain interface {
	Reconcile(ctx context.Context, actual Reconciler) (next Reconciler, err error)
}

type Reconciler interface {
	GetAll(ctx context.Context) ([]*ChangeLog, error)
}

type Local struct {
	opts options
	next domains.Chain
}

func NewLocal(opts ...Option) *Local {
	l := &Local{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&l.opts)
	}

	return l
}

func (r *Local) Execute(ctx context.Context, p *domains.Changelog) error {
	changelog, err := r.GetAll()
	if err != nil {
		return err
	}

	if p != nil {
		diff := p.Difference(changelog)
		r.opts.logger.Info("log", "difference", diff)

		if diff != nil && diff.Revisions != nil {
			var count int

			for i := range diff.Revisions {
				for j := range diff.Revisions[i].Migrations {
					r.opts.logger.Info("Local migration", "name", diff.Revisions[i].Migrations[j].Name)

					count++
				}
			}

			return fmt.Errorf("%d migrations have a different state than changelog", count)
		}
	}

	if r.next == nil {
		return nil
	}

	return r.next.Execute(ctx, changelog)
}

func (r *Local) SetNext(next domains.Chain) domains.Chain {
	r.next = next

	return r.next
}

func (r *Local) GetAll() (*domains.Changelog, error) {
	changelog := &domains.Changelog{}

	err := filepath.Walk(r.opts.dirPath, func(file string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		if !strings.HasSuffix(file, ".up.sql") {
			return nil
		}

		rel := file
		if r.opts.dirPath != "." {
			rel = file[len(r.opts.dirPath)+1:]
		}

		return changelog.Add(r.opts.dirPath, filepath.ToSlash(rel))
	})
	if err != nil {
		return nil, err
	}

	return changelog, nil
}
