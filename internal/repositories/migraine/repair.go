package migraine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/sqltext"
)

const (
	RepairDirectionUp   = "up"
	RepairDirectionDown = "down"
)

var ErrRepairOperationNotFound = errors.New("repair operation not found")

// RepairOperation is a durable journal entry for a non-transactional UP or
// DOWN whose SQL and revision bookkeeping cannot commit atomically. The row
// is inserted in its own committed transaction before the SQL starts and is
// deleted only after the revision bookkeeping succeeds. Any error, cancel or
// crash in between leaves the row behind so the next apply refuses to guess.
type RepairOperation struct {
	ID        uuid.UUID
	Direction string
	Tag       string
	Name      string
	Checksum  string
	DownSQL   string
	CreatedAt time.Time
}

// ListRepairOperations returns every unresolved repair marker in the order it
// was created. A missing repair table (before the first confirmed apply or
// init) reads as empty.
func (r *Repo) ListRepairOperations(ctx context.Context) ([]RepairOperation, error) {
	rows, err := r.source.ListRepairOperations(ctx)
	if err != nil {
		if isUndefinedTable(err) {
			return nil, nil
		}

		return nil, err
	}

	ops := make([]RepairOperation, 0, len(rows))
	for _, row := range rows {
		ops = append(ops, repairOperationFromRow(row))
	}

	return ops, nil
}

// GetRepairOperation returns a single repair marker by its UUID.
func (r *Repo) GetRepairOperation(ctx context.Context, id uuid.UUID) (*RepairOperation, error) {
	row, err := r.source.GetRepairOperation(ctx, pgUUID(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRepairOperationNotFound
		}

		return nil, err
	}

	op := repairOperationFromRow(row)

	return &op, nil
}

// BeginRepairOperation persists the marker before any non-transactional SQL
// runs. The standalone INSERT commits in its own transaction on the pool, so a
// later rollback of migration SQL cannot take the marker with it.
func (r *Repo) BeginRepairOperation(ctx context.Context, op RepairOperation) error {
	if op.Direction != RepairDirectionUp && op.Direction != RepairDirectionDown {
		return errors.New("repair operation direction must be up or down")
	}

	if op.Name == "" {
		return errors.New("repair operation migration name is required")
	}

	if op.ID == uuid.Nil {
		op.ID = uuid.New()
	}

	var downSQL *string
	if op.DownSQL != "" {
		downSQL = &op.DownSQL
	}

	return r.source.InsertRepairOperation(ctx, &revisions.InsertRepairOperationParams{
		ID:        pgUUID(op.ID),
		Direction: op.Direction,
		Tag:       op.Tag,
		Name:      op.Name,
		Checksum:  op.Checksum,
		DownSql:   downSQL,
	})
}

// FinishRepairOperation removes the marker after revision bookkeeping has
// committed. Deleting an already-removed marker is a no-op.
func (r *Repo) FinishRepairOperation(ctx context.Context, id uuid.UUID) error {
	return r.source.DeleteRepairOperation(ctx, pgUUID(id))
}

// CompleteRepairOperation reconciles the revision table with a completed
// non-transactional operation and removes its marker in a single transaction:
//   - UP records the active revision using the checksum and down_sql captured
//     in the marker. If a crashed run already recorded that revision, the
//     insert is skipped and only the leftover marker is removed.
//   - DOWN soft-deletes the active revision; an already-soft-deleted revision
//     is left untouched.
func (r *Repo) CompleteRepairOperation(ctx context.Context, id uuid.UUID) error {
	return r.WithTx(ctx, func(q revisions.Querier) error {
		row, err := q.DeleteRepairOperationReturning(ctx, pgUUID(id))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrRepairOperationNotFound
			}

			return err
		}

		op := repairOperationFromRow(row)

		switch op.Direction {
		case RepairDirectionUp:
			booked, checkErr := q.HasActiveRevisionForRepair(ctx, &revisions.HasActiveRevisionForRepairParams{
				Name:     op.Name,
				Checksum: op.Checksum,
			})
			if checkErr != nil {
				return fmt.Errorf("check active revision for repair: %w", checkErr)
			}

			if booked {
				return nil
			}

			var downSQL *string
			if sqltext.HasStatements(op.DownSQL) {
				downSQL = &op.DownSQL
			}

			insertErr := q.InsertRevision(ctx, &revisions.InsertRevisionParams{
				Tag:      op.Tag,
				Name:     op.Name,
				Checksum: op.Checksum,
				DownSql:  downSQL,
			})
			if insertErr != nil {
				return fmt.Errorf("record repaired up revision: %w", insertErr)
			}
		case RepairDirectionDown:
			deleteErr := q.SoftDeleteRevisionByName(ctx, op.Name)
			if deleteErr != nil {
				return fmt.Errorf("retire repaired down revision: %w", deleteErr)
			}
		default:
			return fmt.Errorf("unsupported repair direction %q", op.Direction)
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

// AbortRepairOperation reconciles the revision table with an operation the
// operator confirmed did NOT complete (or manually undid) and removes its
// marker in a single transaction:
//   - UP soft-deletes any active revision for the name, so bookkeeping left by
//     a crashed run (or an earlier completed resolution) does not hide a
//     manually undone migration. With no active row this is a no-op.
//   - DOWN keeps an already-active revision untouched; if the crashed run had
//     committed the soft-delete, the most recent soft-deleted row is
//     reactivated (or inserted from the marker if none remains).
//
// An unknown id is an error rather than a silent no-op so a mistyped UUID
// cannot pass unnoticed.
func (r *Repo) AbortRepairOperation(ctx context.Context, id uuid.UUID) error {
	return r.WithTx(ctx, func(q revisions.Querier) error {
		row, err := q.DeleteRepairOperationReturning(ctx, pgUUID(id))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrRepairOperationNotFound
			}

			return err
		}

		op := repairOperationFromRow(row)

		switch op.Direction {
		case RepairDirectionUp:
			err = q.SoftDeleteRevisionByName(ctx, op.Name)
			if err != nil {
				return fmt.Errorf("soft-delete uncompleted up revision: %w", err)
			}
		case RepairDirectionDown:
			active, err := q.HasActiveRevisionForRepair(ctx, &revisions.HasActiveRevisionForRepairParams{
				Name:     op.Name,
				Checksum: "",
			})
			if err != nil {
				return fmt.Errorf("check active revision for repair: %w", err)
			}

			if active {
				return nil
			}

			restored, err := q.RestoreSoftDeletedRevisionByName(ctx, op.Name)
			if err != nil {
				return fmt.Errorf("restore soft-deleted down revision: %w", err)
			}

			if restored > 0 {
				return nil
			}

			var downSQL *string
			if sqltext.HasStatements(op.DownSQL) {
				downSQL = &op.DownSQL
			}

			insertErr := q.InsertRevision(ctx, &revisions.InsertRevisionParams{
				Tag:      op.Tag,
				Name:     op.Name,
				Checksum: op.Checksum,
				DownSql:  downSQL,
			})
			if insertErr != nil {
				return fmt.Errorf("record restored down revision: %w", insertErr)
			}
		default:
			return fmt.Errorf("unsupported repair direction %q", op.Direction)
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

func repairOperationFromRow(row *revisions.MigraineRepairOperation) RepairOperation {
	op := RepairOperation{
		ID:        uuid.UUID(row.ID.Bytes),
		Direction: row.Direction,
		Tag:       row.Tag,
		Name:      row.Name,
		Checksum:  row.Checksum,
		DownSQL:   "",
		CreatedAt: row.CreatedAt.Time,
	}
	if row.DownSql != nil {
		op.DownSQL = *row.DownSql
	}

	return op
}

func pgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte(id), Valid: true}
}
