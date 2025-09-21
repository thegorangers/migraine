package datastruct

const (
	DSNFlag             = "dsn"
	DefaultMigrationDir = "migrations"
	ModePlain           = "plain"
	ModeChangeSet       = "change-set"
	ModeFlag            = "mode"
	DirFlag             = "dir"
	ChangeSetFlag       = "change-set"
	StrictFlag          = "strict"
	EmptyString         = ""
	MigrationsStr       = "migrations"
	ChangeSetStart      = "// start change set"
	ChangeSetEnd        = "// end change set"
	ModeUp              = "up"
	ModeDown            = "down"
	LoggerHandlerJSON   = "json"
	LoggerHandlerTEXT   = "text"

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
