package storages

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/thegorangers/migraine/internal/datasource/initcmd"
)

var ErrConnecting = errors.New("error connecting to database")

type Repo struct {
	conn *pgx.Conn
}

func NewRepo(conn *pgx.Conn) *Repo {
	return &Repo{
		conn: conn,
	}
}

func (r *Repo) CreateMigraineRevisionsTable(ctx context.Context) error {
	querier := initcmd.New(r.conn)

	if err := querier.CreateUUIDExtension(ctx); err != nil {
		return err
	}

	tx, err := r.conn.Begin(ctx)
	if err != nil {
		return nil
	}
	defer r.closeTx(ctx, tx)

	if err := querier.WithTx(tx).CreateMigraineRevisionsTable(ctx); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *Repo) Terminate(ctx context.Context) error {
	if r.conn != nil {
		if err := r.conn.Close(ctx); err != nil {
			return err
		}
	}

	return nil
}

func (r *Repo) closeTx(ctx context.Context, tx pgx.Tx) {
	if tx != nil {
		_ = tx.Rollback(ctx)
	}
}
