package datastruct

const (
	CodeGeneralError     = 1
	CodeCommandNotFound  = 127
	CodeScriptTerminated = 130
)

const (
	EnvPrefix = "MIGRAINE"
)

const (
	DSNFlag       = "dsn"
	ModeFlag      = "mode"
	DirFlag       = "dir"
	NameFlag      = "name"
	ChangeSetFlag = "change-set"
	StrictFlag    = "strict"
	StrategyFlag  = "strategy"
	SourceFlag    = "source"
	ConfigFlag    = "config"
)

const (
	DefaultMigrationDir = "migrations"
	DefaultChangeSet    = "none"
	EmptyString         = ""
	ChangeSetStart      = "// start change set"
	ChangeSetEnd        = "// end change set"
	ModeUp              = "up"
	ModeDown            = "down"
	LoggerHandlerJSON   = "json"
	LoggerHandlerTEXT   = "text"

	MigrationTemplate     = "-- +tx\n"
	MigrationTemplateNoTx = "-- -tx\n"

	MigraineConfigFileName = "migraine.yaml"
	ChangeLogFileName      = "changelog.yml"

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
