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
	fileName := fmt.Sprintf("%s.up.sql", migration.Name)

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
	downFileName := fmt.Sprintf("%s.down.sql", migration.Name)

	downFilePath, findErr := utils.FindFile(e.migrationDir, downFileName)
	if findErr == nil {
		downContent, readErr := os.ReadFile(downFilePath)
		if readErr == nil {
			downSQL = string(downContent)
		}
	}

	// Determine transaction strategy from migration metadata
	inTransaction := migration.ShouldUseTransactionForUp()

	// Execute SQL
	if err := e.dbExecutor.ExecSQL(ctx, sql, inTransaction); err != nil {
		return fmt.Errorf("failed to execute migration: %w", err)
	}

	// Record migration with deploy tag
	checksum := ""
	if migration.Hash != nil {
		checksum = migration.Hash.Up
	}

	if err := e.dbExecutor.RecordMigration(ctx, tag, migration.Name, checksum, downSQL); err != nil {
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

	// Determine transaction strategy from migration metadata
	inTransaction := migration.ShouldUseTransactionForDown()

	// Execute SQL
	if err := e.dbExecutor.ExecSQL(ctx, downSQL, inTransaction); err != nil {
		return fmt.Errorf("failed to execute rollback: %w", err)
	}

	// Remove migration record from changelog_to_db
	if err := e.dbExecutor.DeleteMigration(ctx, tag, migration.Name); err != nil {
		return fmt.Errorf("failed to delete migration record: %w", err)
	}

	return nil
}
