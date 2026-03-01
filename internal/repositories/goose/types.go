package goose

// GooseRevision represents a single goose migration revision from the database.
type GooseRevision struct {
	ID        int32
	VersionID int64
	IsApplied bool
}

// ParsedGooseMigration represents a parsed goose migration file content.
type ParsedGooseMigration struct {
	Content string
	IsTx    bool
	Done    bool
	Name    string
}

// ParseGooseMigrationFileParams holds parameters for parsing a goose migration file.
type ParseGooseMigrationFileParams struct {
	RevisionVersionID string
	FileName          string
	Done              bool
	MigDir            string
}

// Goose marker constants used when parsing goose migration files.
const (
	GooseUpMark             = "-- +goose Up"
	GooseDownMark           = "-- +goose Down"
	GooseStatementBeginMark = "-- +goose StatementBegin"
	GooseStatementEndMark   = "-- +goose StatementEnd"
	GooseNoTransactionMark  = "-- +goose NO TRANSACTION"
	GooseUP                 = "UP"
	GooseDOWN               = "DOWN"
	GooseMovedDirName       = "goose_migrations"
)
