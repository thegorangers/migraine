package migraine

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
)

const (
	RepairDirectionUp   = "up"
	RepairDirectionDown = "down"
)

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
// was created.
func (r *Repo) ListRepairOperations(ctx context.Context) ([]RepairOperation, error) {
	rows, err := r.source.ListRepairOperations(ctx)
	if err != nil {
		return nil, err
	}

	ops := make([]RepairOperation, 0, len(rows))
	for _, row := range rows {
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

		ops = append(ops, op)
	}

	return ops, nil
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
		ID:        pgtype.UUID{Bytes: [16]byte(op.ID), Valid: true},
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
	return r.source.DeleteRepairOperation(ctx, pgtype.UUID{Bytes: [16]byte(id), Valid: true})
}
