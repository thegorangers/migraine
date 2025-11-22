package database

import (
	"context"
	"fmt"

	"github.com/thegorangers/migraine/internal/domains"
)

type MigraineRepository interface {
	GetRevisions(ctx context.Context) (*domains.Changelog, error)
}

type Database struct {
	opts    options
	migRepo MigraineRepository
	next    domains.Chain
}

func NewDatabase(repo MigraineRepository, opts ...Option) *Database {
	db := &Database{
		migRepo: repo,
		opts:    defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&db.opts)
	}

	return db
}

func (d *Database) Execute(ctx context.Context, p *domains.Changelog) error {
	revisions, err := d.migRepo.GetRevisions(ctx)
	if err != nil {
		return err
	}

	if p != nil {
		diff := p.Difference(revisions)

		if diff != nil && diff.Revisions != nil {
			var count int

			for i := range diff.Revisions {
				for j := range diff.Revisions[i].Migrations {
					d.opts.logger.Warn("Changelog migration", "name", diff.Revisions[i].Migrations[j].Name)

					count++
				}
			}

			d.opts.logger.Warn(fmt.Sprintf("%d migrations from changelog not applied to DB", count))

			return nil
		}
	}

	if d.next == nil {
		return nil
	}

	return d.next.Execute(ctx, revisions)
}

func (d *Database) SetNext(next domains.Chain) domains.Chain {
	d.next = next

	return d.next
}
