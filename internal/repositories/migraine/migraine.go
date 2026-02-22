package migraine

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/thegorangers/migraine/internal/app"
	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/datasource/revisions"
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

func (r *Repo) GetRevisions(ctx context.Context) (*domains.Changelog, error) {
	dbRevisions, err := r.source.GetMigraineRevisions(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, consts.ErrNoRows
		}

		return nil, err
	}

	changelog := new(domains.Changelog)
	for i := range dbRevisions {
		//nolint:exhaustruct // Hash computed at runtime, Transactional defaults to nil
		changelog.Revisions = append(changelog.Revisions, &domains.Migration{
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

func (r *Repo) SaveDbChangeSet(ctx context.Context, changeSet *app.ChangeSet) error {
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
func (r *Repo) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return r.conn.Exec(ctx, sql, args...)
}

func (r *Repo) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return r.conn.Query(ctx, sql, args...)
}

func (r *Repo) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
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
	_ string, // tag unused for rollback — soft-delete by name
	migration *domains.Migration,
	sqlContent string,
) error {
	// Determine transaction strategy from migration metadata
	inTransaction := migration.ShouldUseTransactionForDown()

	// Execute SQL
	if err := r.ExecMigration(ctx, sqlContent, inTransaction); err != nil {
		return err
	}

	// Soft-delete migration record by name (regardless of original tag)
	return r.SoftDeleteRevisionByName(ctx, migration.Name)
}

// GetRevisionsNewerThanTag returns migrations applied after the target tag
func (r *Repo) GetRevisionsNewerThanTag(ctx context.Context, tag string) ([]*domains.Migration, error) {
	rows, err := r.source.GetRevisionsNewerThanTag(ctx, tag)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}

		return nil, err
	}

	migrations := make([]*domains.Migration, 0, len(rows))
	for _, row := range rows {
		//nolint:exhaustruct // Hash computed at runtime, Transactional defaults to nil
		migrations = append(migrations, &domains.Migration{
			Name: row.Name,
		})
	}

	return migrations, nil
}

// SoftDeleteRevisionByName soft-deletes a migration record by name
func (r *Repo) SoftDeleteRevisionByName(ctx context.Context, name string) error {
	return r.source.SoftDeleteRevisionByName(ctx, name)
}
