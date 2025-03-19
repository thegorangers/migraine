package storages

import (
	"context"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5"

	"github.com/thegorangers/migraine/internal/datasource/initcmd"
)

type Repo struct {
	conn *pgx.Conn
}

func NewRepo() *Repo {
	return &Repo{}
}

func (r *Repo) CreateInitTable(ctx context.Context, dsn string) error {
	log.Println("Create init table")

	if err := r.connect(ctx, dsn); err != nil {
		return err
	}
	defer r.close(ctx)

	return initcmd.New(r.conn).CreateInitTable(ctx)
}

func (r *Repo) Terminate(ctx context.Context) {
	_ = r.close(ctx)
}

func (r *Repo) connect(ctx context.Context, dsn string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("error connecting to database: %v", err)
	}

	r.conn = conn
	return nil
}

func (r *Repo) close(ctx context.Context) error {
	if r.conn != nil {
		return r.conn.Close(ctx)
	}

	return nil
}
