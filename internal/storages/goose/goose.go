package goose

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/thegorangers/migraine/internal/datasource/goose_revisions"
	"github.com/thegorangers/migraine/internal/datastruct"
)

type ConnectionPool interface {
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
	goose_revisions.DBTX
}

type Database interface {
	goose_revisions.Querier
	WithTx(tx pgx.Tx) *goose_revisions.Queries
}

type Repo struct {
	conn   ConnectionPool
	source Database
}

func NewRepo(conn ConnectionPool) *Repo {
	return &Repo{
		conn:   conn,
		source: goose_revisions.New(conn),
	}
}

func (r *Repo) WithTx(ctx context.Context, f func(_ goose_revisions.Querier) error, opts pgx.TxOptions) error {
	tx, err := r.conn.BeginTx(ctx, opts)
	if err != nil {
		return err
	}

	if _err := f(r.source.WithTx(tx)); _err != nil {
		return errors.Join(_err, tx.Rollback(ctx))
	}

	return tx.Commit(ctx)
}

func (r *Repo) GetGooseRevisions(ctx context.Context) ([]*datastruct.GooseRevision, error) {
	rows, err := r.source.GetGooseRevisions(ctx)
	if err != nil {
		return nil, err
	}

	gooseRevisions := make([]*datastruct.GooseRevision, 0, len(rows))

	for _, row := range rows {
		gooseRevisions = append(gooseRevisions, &datastruct.GooseRevision{
			ID:        row.ID,
			VersionID: row.VersionID,
			IsApplied: row.IsApplied,
		})
	}

	return gooseRevisions, nil
}
