package consts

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
)

const (
	DefaultMigrationDir    = "migrations"
	DefaultChangeSet       = "none"
	LoggerHandlerJSON      = "json"
	LoggerHandlerTEXT      = "text"
	MigrationTemplate      = "-- +tx\n"
	MigrationTemplateNoTx  = "-- -tx\n"
	MigraineConfigFileName = "migraine.yaml"
	ChangeLogFileName      = "changelog.yml"
)
