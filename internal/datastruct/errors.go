package datastruct

import "errors"

var (
	ErrNoRows                      = errors.New("no rows")
	ErrDbEmptyLockNotEmpty         = errors.New("db revisions empty, lockfile revisions not empty")
	ErrRevisionDivergence          = errors.New("there is a divergence between db and lockfile revisions")
	ErrUnexpectedChecksum          = errors.New("unexpected migration checksum")
	ErrUnexpectedMode              = errors.New("unexpected mode in config")
	ErrMissedMigrations            = errors.New("missed migrations")
	ErrUnexpectedChangeSetChecksum = errors.New("unexpected change-set checksum")
	ErrOldChangeSet                = errors.New("can't create migrations in an old change-set")

	ErrEmptyName = errors.New("filename cannot be empty")

	ErrGooseRevisionFileMissing = errors.New("missing file for goose revision")
)

// lockfile errors.
var (
	ErrEmbeddedChangeSet      = errors.New("unexpected embedded change-set")
	ErrUnexpectedChangeSetEnd = errors.New("unexpected change-set end")
	ErrEmptyChangeSet         = errors.New("empty change-set")
	ErrChangeSetNotClosed     = errors.New("change-set not closed")
)
