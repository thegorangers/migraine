package storages

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/datastruct"
)

type ConnectionPool interface {
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
	revisions.DBTX
}

type Database interface {
	revisions.Querier
	WithTx(tx pgx.Tx) *revisions.Queries
}

type Repo struct {
	conn   ConnectionPool
	source Database
}

func NewRepo(conn ConnectionPool) *Repo {
	return &Repo{
		conn:   conn,
		source: revisions.New(conn),
	}
}

func (r *Repo) CreateMigraineRevisionsTable(ctx context.Context) error {
	if err := r.source.CreateUUIDExtension(ctx); err != nil {
		return err
	}

	//nolint:exhaustruct
	return r.WithTx(ctx, func(querier revisions.Querier) error {
		return querier.CreateMigraineRevisionsTable(ctx)
	}, pgx.TxOptions{})
}

func (r *Repo) GetMigraineRevisions(ctx context.Context) (datastruct.MigraineRevisions, error) {
	dbRevisions, err := r.source.GetMigraineRevisions(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, datastruct.ErrNoRows
		}

		return nil, err
	}

	revsMap := make(map[string][]*revisions.MigraineRevision)

	revs := make(datastruct.MigraineRevisions, 0, 1)

	for _, dbRevision := range dbRevisions {
		revsMap[dbRevision.Tag] = append(revsMap[dbRevision.Tag], dbRevision)
	}

	for _, dbRevision := range dbRevisions {
		dbRevs := revsMap[dbRevision.Tag]
		if dbRevs != nil {
			cs := &datastruct.ChangeSet{
				Tag:        dbRevision.Tag,
				Migrations: make([]*datastruct.Migration, 0, 1),
			}

			for _, dbRev := range dbRevs {
				mig := &datastruct.Migration{
					Tag:      dbRev.Tag,
					Name:     dbRev.Name,
					Checksum: dbRev.Checksum,
				}
				cs.Migrations = append(cs.Migrations, mig)
			}

			if len(cs.Migrations) > 0 {
				revs = append(revs, cs)
			}

			revsMap[dbRevision.Tag] = nil
		}
	}

	return revs, nil
}

func (r *Repo) WithTx(ctx context.Context, f func(_ revisions.Querier) error, opts pgx.TxOptions) error {
	tx, err := r.conn.BeginTx(ctx, opts)
	if err != nil {
		return err
	}

	if _err := f(r.source.WithTx(tx)); _err != nil {
		return errors.Join(_err, tx.Rollback(ctx))
	}

	return tx.Commit(ctx)
}

func (r *Repo) ExecMigration(ctx context.Context, migration string, isTxQuery bool) error {
	exec := func(_ revisions.Querier) error {
		if _, err := r.conn.Exec(ctx, migration); err != nil {
			return err
		}

		return nil
	}

	if isTxQuery {
		return r.WithTx(ctx, exec, pgx.TxOptions{})
	} else {
		if _, err := r.conn.Exec(ctx, migration); err != nil {
			return err
		}
	}

	return nil
}

func (r *Repo) SaveDbChangeSet(ctx context.Context, changeSet *datastruct.ChangeSet) error {
	//nolint:exhaustruct
	return r.WithTx(ctx, func(_ revisions.Querier) error {
		for _, migration := range changeSet.Migrations {
			if err := r.source.InsertRevision(ctx, &revisions.InsertRevisionParams{
				Tag:      migration.Tag,
				Name:     migration.Name,
				Checksum: migration.Checksum,
			}); err != nil {
				return err
			}
		}

		return nil
	}, pgx.TxOptions{})
}

func (r *Repo) DeleteDbChangeSet(ctx context.Context, changeSet string) error {
	return r.WithTx(ctx, func(_ revisions.Querier) error {
		if err := r.source.DeleteChangeSet(ctx, changeSet); err != nil {
			return err
		}

		return nil
	}, pgx.TxOptions{})
}
