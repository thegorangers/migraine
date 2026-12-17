package repair

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/google/uuid"

	"github.com/thegorangers/migraine/internal/repositories/migraine"
)

// Outcome is the operator-confirmed result of the non-transactional SQL that
// left a repair marker behind.
type Outcome string

const (
	// OutcomeCompleted means the migration/rollback SQL committed on the
	// database and revision bookkeeping must catch up with it.
	OutcomeCompleted Outcome = "completed"
	// OutcomeNotCompleted means the SQL did not take effect (or was manually
	// undone), so revision bookkeeping must match the absent change before the
	// repair marker is removed.
	OutcomeNotCompleted Outcome = "not-completed"
)

// ParseOutcome validates the --outcome flag value.
func ParseOutcome(raw string) (Outcome, error) {
	switch Outcome(raw) {
	case OutcomeCompleted, OutcomeNotCompleted:
		return Outcome(raw), nil
	default:
		return "", fmt.Errorf("invalid outcome %q: must be %s or %s", raw, OutcomeCompleted, OutcomeNotCompleted)
	}
}

// Repository is the subset of the migraine repository used by the repair
// workflow.
type Repository interface {
	ListRepairOperations(ctx context.Context) ([]migraine.RepairOperation, error)
	GetRepairOperation(ctx context.Context, id uuid.UUID) (*migraine.RepairOperation, error)
	CompleteRepairOperation(ctx context.Context, id uuid.UUID) error
	AbortRepairOperation(ctx context.Context, id uuid.UUID) error
}

// Option configures the repair use case.
type Option func(*UseCase)

// WithConfirmFunc sets the confirmation callback invoked after the planned
// change has been printed. A nil or false-returning callback leaves the
// database untouched.
func WithConfirmFunc(fn func(ctx context.Context) bool) Option {
	return func(uc *UseCase) {
		uc.confirmFunc = fn
	}
}

// WithOutput sets the destination for the repair plan and result messages.
func WithOutput(w io.Writer) Option {
	return func(uc *UseCase) {
		uc.out = w
	}
}

// UseCase inspects and resolves journaled non-transactional operations.
type UseCase struct {
	repo        Repository
	confirmFunc func(ctx context.Context) bool
	out         io.Writer
}

// New creates a repair use case.
func New(repo Repository, opts ...Option) *UseCase {
	uc := &UseCase{
		repo:        repo,
		confirmFunc: nil,
		out:         os.Stdout,
	}
	for _, opt := range opts {
		opt(uc)
	}

	return uc
}

// List returns every unresolved repair marker without modifying state.
func (uc *UseCase) List(ctx context.Context) ([]migraine.RepairOperation, error) {
	ops, err := uc.repo.ListRepairOperations(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list repair operations: %w", err)
	}

	return ops, nil
}

// Resolve loads the marker by UUID, prints the exact revision change, asks
// for confirmation and applies the outcome atomically. Declining confirmation
// is a successful no-op; unknown IDs and invalid outcomes fail without writes.
func (uc *UseCase) Resolve(ctx context.Context, id uuid.UUID, outcome Outcome) error {
	_, err := ParseOutcome(string(outcome))
	if err != nil {
		return err
	}

	op, err := uc.repo.GetRepairOperation(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to load repair operation %s: %w", id, err)
	}

	_, _ = fmt.Fprintf(uc.out, "Repair operation %s\n", op.ID)
	_, _ = fmt.Fprintf(uc.out, "  direction: %s\n", op.Direction)
	_, _ = fmt.Fprintf(uc.out, "  migration: %s (tag: %s)\n", op.Name, op.Tag)
	_, _ = fmt.Fprintf(uc.out, "  outcome:   %s\n", outcome)
	_, _ = fmt.Fprintf(uc.out, "  change:    %s\n", plannedChange(op, outcome))

	if uc.confirmFunc == nil || !uc.confirmFunc(ctx) {
		_, _ = fmt.Fprintln(uc.out, "Cancelled; no changes made.")

		return nil
	}

	switch outcome {
	case OutcomeCompleted:
		err = uc.repo.CompleteRepairOperation(ctx, id)
	case OutcomeNotCompleted:
		err = uc.repo.AbortRepairOperation(ctx, id)
	default:
		return errors.New("unreachable repair outcome")
	}

	if err != nil {
		return fmt.Errorf("failed to resolve repair operation %s: %w", id, err)
	}

	_, _ = fmt.Fprintf(uc.out, "Resolved repair operation %s as %s.\n", id, outcome)

	return nil
}

func plannedChange(op *migraine.RepairOperation, outcome Outcome) string {
	if outcome == OutcomeNotCompleted {
		if op.Direction == migraine.RepairDirectionDown {
			return fmt.Sprintf(
				"restore active revision %q (checksum: %s, down_sql: %s) if soft-deleted, and delete repair marker",
				op.Name, op.Checksum, op.DownSQL,
			)
		}

		return fmt.Sprintf(
			"soft-delete active revision %q if committed bookkeeping left one, and delete repair marker",
			op.Name,
		)
	}

	if op.Direction == migraine.RepairDirectionDown {
		return fmt.Sprintf("soft-delete active revision %q and delete repair marker", op.Name)
	}

	return fmt.Sprintf(
		"insert active revision %q (checksum: %s, down_sql: %s) if not already recorded, and delete repair marker",
		op.Name, op.Checksum, op.DownSQL,
	)
}
