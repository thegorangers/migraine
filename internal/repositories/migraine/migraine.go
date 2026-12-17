package migraine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/sqltext"
)

// unlockTimeout bounds the advisory-unlock call made on a background context,
// so a cancelled apply cannot leave it waiting forever.
const unlockTimeout = 5 * time.Second

// applyLockKey is the int64 key passed to pg_advisory_lock to serialize
// concurrent `migraine apply` invocations against the same database.
//
// This is an arbitrary constant chosen once for this project; it is NOT
// derived from any standard hash of "migraine-apply" or similar. If you
// need to avoid a collision with another tool using advisory locks in
// your database, file an issue and we'll consider relocating it (the key
// is exposed in docs/concurrency.md so operators can audit pg_locks).
const applyLockKey int64 = 7392040847

// pgUndefinedTable is PostgreSQL SQLSTATE 42P01 (undefined_table). Planning
// and the repair guard read before confirmation creates the tracking schema,
// so an absent table means "nothing recorded yet", not a failure.
const pgUndefinedTable = "42P01"

func isUndefinedTable(err error) bool {
	var pgErr *pgconn.PgError

	return errors.As(err, &pgErr) && pgErr.Code == pgUndefinedTable
}

type ConnectionPool interface {
	// Acquire pins a connection from the pool. Required by AcquireApplySessionLock
	// because pg_advisory_lock is session-scoped (tied to a single connection).
	Acquire(ctx context.Context) (*pgxpool.Conn, error)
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

// AcquireApplySessionLock takes a session-scoped PostgreSQL advisory lock that
// serializes concurrent `migraine apply` invocations against this database.
// The lock is held on a pinned connection from the pool for the duration of
// the apply session. It BLOCKS if another session holds the lock — the loser
// unblocks after the winner finishes and finds nothing to apply (matching the
// existing skip-if-unchanged contract).
//
// The returned release function MUST be called (deferred) to release the lock
// and return the connection to the pool. We explicitly invoke pg_advisory_unlock
// before Release() rather than relying on pool internals for teardown.
func (r *Repo) AcquireApplySessionLock(ctx context.Context) (func(), error) {
	conn, err := r.conn.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire connection for apply lock: %w", err)
	}

	_, lockErr := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", applyLockKey)
	if lockErr != nil {
		conn.Release()

		return nil, fmt.Errorf("acquire apply lock: %w", lockErr)
	}

	return func() { //nolint:contextcheck // detaching from the apply ctx is the point; see below
		// Best-effort unlock; if it fails (e.g. connection already broken), the
		// lock auto-releases when the underlying TCP session closes. We still
		// always return the conn to the pool.
		// Use a background ctx for unlock so cancellation of the apply ctx does
		// not strand the lock on a still-healthy connection.
		unlockCtx, cancel := context.WithTimeout(context.Background(), unlockTimeout)
		defer cancel()

		_, _ = conn.Exec(unlockCtx, "SELECT pg_advisory_unlock($1)", applyLockKey)
		conn.Release()
	}, nil
}

func (r *Repo) CreateMigraineRevisionsTable(ctx context.Context) error {
	err := r.source.CreateUUIDExtension(ctx)
	if err != nil {
		return err
	}

	err = r.WithTx(ctx, func(querier revisions.Querier) error {
		err := querier.CreateMigraineRevisionsTable(ctx)
		if err != nil {
			return err
		}

		return querier.CreateMigraineRepairOperationsTable(ctx)
	}, pgx.TxOptions{
		IsoLevel:       "",
		AccessMode:     "",
		DeferrableMode: "",
		BeginQuery:     "",
		CommitQuery:    "",
	})
	if err != nil {
		return err
	}

	// Ensure down_sql column exists on pre-existing tables
	return r.source.AddDownSqlColumn(ctx)
}

func (r *Repo) GetRevisions(ctx context.Context) (*domains.Changelog, error) {
	dbRevisions, err := r.source.GetMigraineRevisions(ctx)
	if err != nil {
		if isUndefinedTable(err) {
			return &domains.Changelog{Version: "", Revisions: nil}, nil
		}

		if errors.Is(err, pgx.ErrNoRows) {
			return nil, consts.ErrNoRows
		}

		return nil, err
	}

	changelog := new(domains.Changelog)
	for i := range dbRevisions {
		changelog.Revisions = append(changelog.Revisions, &domains.Migration{
			Name:          dbRevisions[i].Name,
			Transactional: nil,
			Hash: &domains.MigrationHash{
				Up:   dbRevisions[i].Checksum,
				Down: "",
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

	_err := f(r.source.WithTx(tx))
	if _err != nil {
		return errors.Join(_err, tx.Rollback(ctx))
	}

	return tx.Commit(ctx)
}

func (r *Repo) ExecMigration(ctx context.Context, migration string, isTxQuery bool) error {
	if isTxQuery {
		return r.execInTx(ctx, func(tx pgx.Tx, _ revisions.Querier) error {
			_, err := tx.Exec(ctx, migration)

			return err
		}, pgx.TxOptions{
			IsoLevel:       "",
			AccessMode:     "",
			DeferrableMode: "",
			BeginQuery:     "",
			CommitQuery:    "",
		})
	}

	_, err := r.conn.Exec(ctx, migration)

	return err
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
func (r *Repo) RecordMigration(ctx context.Context, tag, name, checksum, downSQL string) error {
	var downSQLPtr *string
	if sqltext.HasStatements(downSQL) {
		downSQLPtr = &downSQL
	}

	return r.InsertRevision(ctx, &revisions.InsertRevisionParams{
		Tag:      tag,
		Name:     name,
		Checksum: checksum,
		DownSql:  downSQLPtr,
	})
}

// GetDownSQL retrieves stored down_sql for a migration - implements SQLExecutor interface
func (r *Repo) GetDownSQL(ctx context.Context, _, name string) (string, error) {
	result, err := r.source.GetDownSQL(ctx, name)
	if err != nil {
		return "", err
	}

	if result == nil {
		return "", nil
	}

	return *result, nil
}

// DeleteMigration removes a migration record - implements SQLExecutor interface
func (r *Repo) DeleteMigration(ctx context.Context, tag, name string) error {
	return r.DeleteRevision(ctx, &revisions.DeleteRevisionParams{
		Tag:  tag,
		Name: name,
	})
}

// Exec implements DBTX by delegating to the underlying connection.
func (r *Repo) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return r.conn.Exec(ctx, sql, args...)
}

func (r *Repo) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return r.conn.Query(ctx, sql, args...)
}

func (r *Repo) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return r.conn.QueryRow(ctx, sql, args...)
}

// ApplyMigrationFromFile executes a migration from file and records it.
// When the migration supports transactional execution, the SQL and the revision
// INSERT run in a single transaction so they commit or roll back together.
func (r *Repo) ApplyMigrationFromFile(
	ctx context.Context,
	tag string,
	migration *domains.Migration,
	sqlContent string,
	downSQL string,
) error {
	// The statements are the argument, so ask them rather than the metadata:
	// a CONCURRENTLY migration that declared nothing would otherwise be wrapped
	// in a transaction PostgreSQL refuses to run it in.
	inTransaction := migration.ShouldUseTransactionForUpSQL(sqlContent)

	checksum := ""
	if migration.Hash != nil {
		checksum = migration.Hash.Up
	}

	// A down migration holding nothing but comments is a rollback that was
	// never written. Recording it would let a later rollback execute the
	// comment, retire the revision and report success with the schema
	// untouched, so it is stored as absent instead.
	var downSQLPtr *string
	if sqltext.HasStatements(downSQL) {
		downSQLPtr = &downSQL
	}

	params := &revisions.InsertRevisionParams{
		Tag:      tag,
		Name:     migration.Name,
		Checksum: checksum,
		DownSql:  downSQLPtr,
	}

	if inTransaction {
		return r.execInTx(ctx, func(tx pgx.Tx, q revisions.Querier) error {
			_, execErr := tx.Exec(ctx, sqlContent)
			if execErr != nil {
				return fmt.Errorf("failed to execute migration: %w", execErr)
			}

			err := q.InsertRevision(ctx, params)
			if err != nil {
				return fmt.Errorf("failed to record migration: %w", err)
			}

			return nil
		}, pgx.TxOptions{
			IsoLevel:       "",
			AccessMode:     "",
			DeferrableMode: "",
			BeginQuery:     "",
			CommitQuery:    "",
		})
	}

	// Non-transactional path (e.g. CREATE INDEX CONCURRENTLY): can't wrap in tx.
	// Journal the operation in a separate committed transaction before running
	// the SQL, and keep the marker on any error or cancel so a blind retry is
	// blocked until an operator resolves the ambiguity with `migraine repair`.
	op := RepairOperation{
		ID:        uuid.New(),
		Direction: RepairDirectionUp,
		Tag:       tag,
		Name:      migration.Name,
		Checksum:  checksum,
		DownSQL:   downSQL,
		CreatedAt: time.Time{},
	}

	err := r.BeginRepairOperation(ctx, op)
	if err != nil {
		return fmt.Errorf("failed to begin repair operation: %w", err)
	}

	_, execErr := r.conn.Exec(ctx, sqlContent)
	if execErr != nil {
		return fmt.Errorf("failed to execute migration: %w", execErr)
	}

	err = r.source.InsertRevision(ctx, params)
	if err != nil {
		return fmt.Errorf("failed to record migration: %w", err)
	}

	err = r.FinishRepairOperation(ctx, op.ID)
	if err != nil {
		return fmt.Errorf("failed to finish repair operation: %w", err)
	}

	return nil
}

// RollbackMigrationFromFile runs a down migration and retires its revision
// record, mirroring ApplyMigrationFromFile.
//
// The two halves commit together whenever the SQL permits it. Splitting them
// is what leaves a rolled-back schema behind an active revision row: the next
// run replays the same down SQL, and a DROP without IF EXISTS then fails on
// every attempt with no way forward.
//
// The transaction strategy is derived from the SQL rather than from migration,
// which may be nil here — on a rollback, changelog.yml describes the release
// being rolled back to and usually does not mention this migration at all.
func (r *Repo) RollbackMigrationFromFile(
	ctx context.Context,
	tag string, // recorded in the repair journal; soft-delete itself is by name
	migration *domains.Migration,
	sqlContent string,
) error {
	name := revisionName(migration)
	if name == "" {
		return errors.New("rollback: migration name is unknown")
	}

	if migration.ShouldUseTransactionForDownSQL(sqlContent) {
		return r.execInTx(ctx, func(tx pgx.Tx, q revisions.Querier) error {
			_, execErr := tx.Exec(ctx, sqlContent)
			if execErr != nil {
				return fmt.Errorf("failed to execute rollback: %w", execErr)
			}

			err := q.SoftDeleteRevisionByName(ctx, name)
			if err != nil {
				return fmt.Errorf("failed to retire revision record: %w", err)
			}

			return nil
		}, pgx.TxOptions{
			IsoLevel:       "",
			AccessMode:     "",
			DeferrableMode: "",
			BeginQuery:     "",
			CommitQuery:    "",
		})
	}

	// Statements such as DROP INDEX CONCURRENTLY cannot run inside a
	// transaction, so the two halves cannot be made atomic here. Journal the
	// rollback before running the SQL and remove the marker only once the
	// revision soft-delete commits, so an ambiguous outcome blocks apply until
	// it is reconciled explicitly via `migraine repair`.
	var checksum string
	if migration.Hash != nil {
		checksum = migration.Hash.Down
	}

	op := RepairOperation{
		ID:        uuid.New(),
		Direction: RepairDirectionDown,
		Tag:       tag,
		Name:      name,
		Checksum:  checksum,
		DownSQL:   sqlContent,
		CreatedAt: time.Time{},
	}

	err := r.BeginRepairOperation(ctx, op)
	if err != nil {
		return fmt.Errorf("failed to begin repair operation: %w", err)
	}

	_, err = r.conn.Exec(ctx, sqlContent)
	if err != nil {
		return fmt.Errorf("failed to execute rollback: %w", err)
	}

	err = r.SoftDeleteRevisionByName(ctx, name)
	if err != nil {
		return err
	}

	err = r.FinishRepairOperation(ctx, op.ID)
	if err != nil {
		return fmt.Errorf("failed to finish repair operation: %w", err)
	}

	return nil
}

// revisionName reads the name of a migration that may not be described
// anywhere but in the database.
func revisionName(migration *domains.Migration) string {
	if migration == nil {
		return ""
	}

	return migration.Name
}

// GetRevisionsNewerThanTag returns migrations applied after the target tag
func (r *Repo) GetRevisionsNewerThanTag(ctx context.Context, tag string) ([]*domains.Migration, error) {
	rows, err := r.source.GetRevisionsNewerThanTag(ctx, tag)
	if err != nil {
		if isUndefinedTable(err) || errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}

		return nil, err
	}

	migrations := make([]*domains.Migration, 0, len(rows))
	for _, row := range rows {
		migrations = append(migrations, &domains.Migration{
			Name:          row.Name,
			Transactional: nil,
			Hash:          nil,
		})
	}

	return migrations, nil
}

// SoftDeleteRevisionByName soft-deletes a migration record by name
func (r *Repo) SoftDeleteRevisionByName(ctx context.Context, name string) error {
	return r.source.SoftDeleteRevisionByName(ctx, name)
}

// BaselineUntaggedRevisions sets tag for all active revisions that have an empty tag.
func (r *Repo) BaselineUntaggedRevisions(ctx context.Context, tag string) (int64, error) {
	return r.source.BaselineUntaggedRevisions(ctx, tag)
}

// ListActiveTags returns the deploy tags present in the revisions table.
//
// It exists to tell "roll back to a tag this database has never seen" apart
// from "nothing is newer than that tag": the anchor query yields an empty
// rollback set for both, and only one of them is a mistake.
func (r *Repo) ListActiveTags(ctx context.Context) ([]string, error) {
	tags, err := r.source.ListActiveTags(ctx)
	if err != nil {
		if isUndefinedTable(err) {
			return nil, nil
		}

		return nil, err
	}

	return tags, nil
}

// execInTx runs fn inside a transaction, passing both the raw tx (for arbitrary SQL)
// and a sqlc Querier bound to the tx (for generated queries). On error, the tx is
// rolled back; otherwise it is committed.
func (r *Repo) execInTx(
	ctx context.Context,
	fn func(tx pgx.Tx, q revisions.Querier) error,
	opts pgx.TxOptions,
) error {
	tx, err := r.conn.BeginTx(ctx, opts)
	if err != nil {
		return err
	}

	_err := fn(tx, r.source.WithTx(tx))
	if _err != nil {
		return errors.Join(_err, tx.Rollback(ctx))
	}

	return tx.Commit(ctx)
}
