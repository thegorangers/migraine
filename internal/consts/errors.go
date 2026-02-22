package consts

import "errors"

var (
	ErrNoRows                    = errors.New("no rows")
	ErrGooseRevisionFileMissing  = errors.New("missing file for goose revision")
)
