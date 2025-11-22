package datastruct

const (
	DSNFlag             = "dsn"
	DefaultMigrationDir = "migrations"
	ModeFlag            = "mode"
	DirFlag             = "dir"
	ChangeSetFlag       = "change-set"
	StrictFlag          = "strict"
)

const (
	EmptyString       = ""
	ChangeSetStart    = "// start change set"
	ChangeSetEnd      = "// end change set"
	ModeUp            = "up"
	ModeDown          = "down"
	LoggerHandlerJSON = "json"
	LoggerHandlerTEXT = "text"

	MigrationTemplate     = "-- +tx\n"
	MigrationTemplateNoTx = "-- -tx\n"

	ChangeLogFileName = "changelog.lock"

	GooseUpMark             = "-- +goose Up"
	GooseDownMark           = "-- +goose Down"
	GooseStatementBeginMark = "-- +goose StatementBegin"
	GooseStatementEndMark   = "-- +goose StatementEnd"
	GooseNoTransactionMark  = "-- +goose NO TRANSACTION"
	GooseUP                 = "UP"
	GooseDOWN               = "DOWN"
	GooseMovedDirName       = "goose_migrations"
)

type Strategy string

const StrategyMigraine Strategy = "migraine"

type Mode string

func (m Mode) String() string {
	return string(m)
}

const (
	ModePlain     Mode = "plain"
	ModeChangeSet Mode = "change-set"
)
