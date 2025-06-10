package datastruct

const (
	DSNFlag             = "dsn"
	DefaultMigrationDir = "migrations"
	ModePlain           = "plain"
	ModeChangeSet       = "change-set"
	ModeFlag            = "mode"
	DirFlag             = "dir"
	ChangeSetFlag       = "change-set"
	LockFile            = "migraine.lock"
	EmptyString         = ""
	MigrationsStr       = "migrations"
	ChangeSetStart      = "// start change set"
	ChangeSetEnd        = "// end change set"
	ModeUp              = "up"
	ModeDown            = "down"
	LoggerHandlerJSON   = "json"
	LoggerHandlerTEXT   = "text"

	MigrationTemplate = `-- +migraine
-- SQL in section is executed when this migration is applied.
`

	ChangeLogFileName = "changelog.lock"
)
