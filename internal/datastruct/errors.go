package datastruct

import "errors"

var (
	ErrNoRows              = errors.New("no rows")
	ErrDbEmptyLockNotEmpty = errors.New("db revisions empty, lockfile revisions not empty")
	ErrRevisionDivergence  = errors.New("there is a divergence between db and lockfile revisions")
	ErrConfigKeyNotFound   = errors.New("config key not found")
	ErrUnexpectedMode      = errors.New("unexpected mode in config")
	ErrMissedMigrations    = errors.New("missed migrations")
)

// lockfile errors
var (
	ErrEmbeddedChangeSet      = errors.New("unexpected embedded change-set")
	ErrUnexpectedChangeSetEnd = errors.New("unexpected change-set end")
	ErrEmptyChangeSet         = errors.New("empty change-set")
	ErrChangeSetNotClosed     = errors.New("change-set not closed")
)
