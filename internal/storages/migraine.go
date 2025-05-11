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
	conn ConnectionPool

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

func (r *Repo) GetMigraineRevisions(ctx context.Context) ([]*datastruct.DbRevision, error) {
	dbRevisions, err := r.source.GetMigraineRevisions(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, datastruct.ErrNoRows
		}
		return nil, err
	}

	revs := make([]*datastruct.DbRevision, len(dbRevisions))

	for idx, dbRevision := range dbRevisions {
		revs[idx] = &datastruct.DbRevision{
			ID:        dbRevision.ID.String(),
			Tag:       dbRevision.Tag,
			Name:      dbRevision.Name,
			Checksum:  dbRevision.Checksum,
			Version:   dbRevision.Version,
			CreatedAt: dbRevision.CreatedAt.Time,
			DeletedAt: dbRevision.DeletedAt.Time,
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

func (r *Repo) ExecMigration(ctx context.Context, migration string) error {
	if _, err := r.conn.Exec(ctx, migration); err != nil {
		return err
	}

	return nil
}

func (r *Repo) SaveDbChangeSet(ctx context.Context, changeSet *datastruct.ChangeSet) error {
	//nolint:exhaustruct
	return r.WithTx(ctx, func(querier revisions.Querier) error {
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
