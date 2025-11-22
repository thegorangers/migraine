package changelog

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/pattern"
)

type Changelog struct {
	opts options
	next pattern.Chain
}

func NewChangelog(opts ...Option) *Changelog {
	cl := &Changelog{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&cl.opts)
	}

	return cl
}

func (cl *Changelog) Execute(ctx context.Context, p *domains.Changelog) error {
	changelog, err := cl.GetAll()
	if err != nil {
		return err
	}

	if p != nil {
		diff := p.Difference(changelog)

		if diff != nil && diff.Revisions != nil {
			var count int

			for i := range diff.Revisions {
				for j := range diff.Revisions[i].Migrations {
					cl.opts.logger.Warn("Changelog migration", "name", diff.Revisions[i].Migrations[j].Name)

					count++
				}
			}

			cl.opts.logger.Warn(fmt.Sprintf("%d migrations from changelog not applied to DB", count))

			return nil
		}
	}

	if cl.next == nil {
		return nil
	}

	return cl.next.Execute(ctx, changelog)
}

func (cl *Changelog) SetNext(next pattern.Chain) pattern.Chain {
	cl.next = next

	return cl.next
}

func (cl *Changelog) GetAll() (*domains.Changelog, error) {
	var changelog domains.Changelog

	file, err := os.Open(filepath.Join(cl.opts.dirPath, cl.opts.fileName))
	if err != nil {
		return nil, err
	}

	if _err := yaml.NewDecoder(file).Decode(&changelog); _err != nil {
		return nil, _err
	}

	return &changelog, nil
}
