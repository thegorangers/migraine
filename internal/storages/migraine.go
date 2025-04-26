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

func (r *Repo) GetMigraineRevisions(ctx context.Context) (*datastruct.Revision, error) {
	dbRevision, err := r.source.GetLastMigraineRevision(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, datastruct.ErrNoRows
		}
		return nil, err
	}

	return &datastruct.Revision{
		ID:        dbRevision.ID.String(),
		Tag:       dbRevision.Tag,
		Name:      dbRevision.Name,
		Checksum:  dbRevision.Checksum,
		Version:   dbRevision.Version,
		CreatedAt: dbRevision.CreatedAt.Time,
		DeletedAt: dbRevision.DeletedAt.Time,
	}, nil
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
