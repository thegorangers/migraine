package changelogtodb

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/utils"
)

// FileMigrationExecutor executes migrations from SQL files
type FileMigrationExecutor struct {
	migrationDir string
	dbExecutor   SQLExecutor
	logger       *slog.Logger
}

// SQLExecutor interface for executing SQL against changelog_to_db
type SQLExecutor interface {
	// ExecSQL executes SQL statement(s)
	ExecSQL(ctx context.Context, sql string, inTransaction bool) error

	// RecordMigration records that a migration was applied
	RecordMigration(ctx context.Context, tag, name, checksum, downSQL string) error

	// DeleteMigration removes a migration record from the changelog_to_db
	DeleteMigration(ctx context.Context, tag, name string) error

	// GetDownSQL retrieves stored down_sql for a migration
	GetDownSQL(ctx context.Context, tag, name string) (string, error)
}

// NewFileMigrationExecutor creates executor that reads SQL from files
func NewFileMigrationExecutor(migrationDir string, dbExecutor SQLExecutor, logger *slog.Logger) *FileMigrationExecutor {
	if logger == nil {
		logger = slog.Default()
	}

	return &FileMigrationExecutor{
		migrationDir: migrationDir,
		dbExecutor:   dbExecutor,
		logger:       logger,
	}
}

// ApplyMigration reads and executes .up.sql file
func (e *FileMigrationExecutor) ApplyMigration(ctx context.Context, tag string, migration *domains.Migration) error {
	// Find the migration file by walking the directory
	fileName := migration.Name + ".up.sql"

	filePath, err := utils.FindFile(e.migrationDir, fileName)
	if err != nil {
		return fmt.Errorf("failed to find migration file %s: %w", fileName, err)
	}

	// Read SQL content
	content, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read migration file %s: %w", filePath, err)
	}

	sql := string(content)

	// Best-effort read of .down.sql for storage
	downSQL := ""
	downFileName := migration.Name + ".down.sql"

	downFilePath, findErr := utils.FindFile(e.migrationDir, downFileName)
	if findErr == nil {
		downContent, readErr := os.ReadFile(downFilePath)
		if readErr == nil {
			downSQL = string(downContent)
		}
	}

	// Ask the SQL, not an opinion recorded beside it. Wrapping is the right
	// default — a failure halfway through then leaves nothing behind — but
	// PostgreSQL refuses CONCURRENTLY inside a transaction block, so a
	// migration that never declared anything would fail on its first run. An
	// explicit `transactional:` block still wins.
	inTransaction := migration.ShouldUseTransactionForUpSQL(sql)

	// Execute SQL
	err = e.dbExecutor.ExecSQL(ctx, sql, inTransaction)
	if err != nil {
		return fmt.Errorf("failed to execute migration: %w", err)
	}

	// Record migration with deploy tag
	checksum := ""
	if migration.Hash != nil {
		checksum = migration.Hash.Up
	}

	err = e.dbExecutor.RecordMigration(ctx, tag, migration.Name, checksum, downSQL)
	if err != nil {
		return fmt.Errorf("failed to record migration: %w", err)
	}

	return nil
}

// RollbackMigration retrieves stored down_sql from DB and executes it
func (e *FileMigrationExecutor) RollbackMigration(ctx context.Context, tag string, migration *domains.Migration) error {
	// Retrieve down_sql from database
	downSQL, err := e.dbExecutor.GetDownSQL(ctx, tag, migration.Name)
	if err != nil {
		return fmt.Errorf("failed to get down_sql for migration %s: %w", migration.Name, err)
	}

	if downSQL == "" {
		return fmt.Errorf("no down_sql stored for migration %s, rollback not possible", migration.Name)
	}

	// Ask the SQL, not an opinion recorded beside it. On this path the
	// statements come out of the database and the changelog entry that
	// described them is often gone, so metadata cannot answer — and answering
	// "true" by default is how a CONCURRENTLY rollback ends up wrapped in a
	// transaction PostgreSQL refuses to run it in. An explicit
	// `transactional:` block still wins.
	inTransaction := migration.ShouldUseTransactionForDownSQL(downSQL)

	// Execute SQL
	err = e.dbExecutor.ExecSQL(ctx, downSQL, inTransaction)
	if err != nil {
		return fmt.Errorf("failed to execute rollback: %w", err)
	}

	// Remove migration record from changelog_to_db
	err = e.dbExecutor.DeleteMigration(ctx, tag, migration.Name)
	if err != nil {
		return fmt.Errorf("failed to delete migration record: %w", err)
	}

	return nil
}
