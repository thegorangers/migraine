package migraine

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/domains"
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

func (r *Repo) GetRevisions(ctx context.Context) (*domains.Changelog, error) {
	dbRevisions, err := r.source.GetMigraineRevisions(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, datastruct.ErrNoRows
		}

		return nil, err
	}

	changelog := new(domains.Changelog)
	for i := range dbRevisions {
		changelog.Revisions.Add(dbRevisions[i].Tag, &domains.Migration{
			Type: domains.MigrationTypeSQL,
			Name: dbRevisions[i].Name,
			Hash: &domains.MigrationHash{
				Up: dbRevisions[i].Checksum,
			},
		})
	}

	return changelog, nil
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

// InsertRevision inserts a migration revision record
func (r *Repo) InsertRevision(ctx context.Context, params *revisions.InsertRevisionParams) error {
	return r.source.InsertRevision(ctx, params)
}

// DeleteRevision deletes a migration revision record
func (r *Repo) DeleteRevision(ctx context.Context, params *revisions.DeleteRevisionParams) error {
	return r.source.DeleteRevision(ctx, params)
}

// ExecSQL executes SQL statement(s) - implements SQLExecutor interface
func (r *Repo) ExecSQL(ctx context.Context, sql string, inTransaction bool) error {
	return r.ExecMigration(ctx, sql, inTransaction)
}

// RecordMigration records that a migration was applied - implements SQLExecutor interface
func (r *Repo) RecordMigration(ctx context.Context, tag, name, checksum string) error {
	return r.InsertRevision(ctx, &revisions.InsertRevisionParams{
		Tag:      tag,
		Name:     name,
		Checksum: checksum,
	})
}

// DeleteMigration removes a migration record - implements SQLExecutor interface
func (r *Repo) DeleteMigration(ctx context.Context, tag, name string) error {
	return r.DeleteRevision(ctx, &revisions.DeleteRevisionParams{
		Tag:  tag,
		Name: name,
	})
}

// DBTX interface implementation - delegate to conn
func (r *Repo) Exec(ctx context.Context, sql string, args ...interface{}) (pgconn.CommandTag, error) {
	return r.conn.Exec(ctx, sql, args...)
}

func (r *Repo) Query(ctx context.Context, sql string, args ...interface{}) (pgx.Rows, error) {
	return r.conn.Query(ctx, sql, args...)
}

func (r *Repo) QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row {
	return r.conn.QueryRow(ctx, sql, args...)
}

// ApplyMigrationFromFile executes a migration from file and records it
func (r *Repo) ApplyMigrationFromFile(
	ctx context.Context,
	tag string,
	migration *domains.Migration,
	sqlContent string,
) error {
	// Determine transaction strategy from migration metadata
	inTransaction := migration.ShouldUseTransactionForUp()

	// Execute SQL
	if err := r.ExecMigration(ctx, sqlContent, inTransaction); err != nil {
		return err
	}

	// Record migration
	checksum := ""
	if migration.Hash != nil {
		checksum = migration.Hash.Up
	}

	return r.RecordMigration(ctx, tag, migration.Name, checksum)
}

// RollbackMigrationFromFile executes a migration rollback from file and removes record
func (r *Repo) RollbackMigrationFromFile(
	ctx context.Context,
	tag string,
	migration *domains.Migration,
	sqlContent string,
) error {
	// Determine transaction strategy from migration metadata
	inTransaction := migration.ShouldUseTransactionForDown()

	// Execute SQL
	if err := r.ExecMigration(ctx, sqlContent, inTransaction); err != nil {
		return err
	}

	// Remove migration record from database
	return r.DeleteMigration(ctx, tag, migration.Name)
}
