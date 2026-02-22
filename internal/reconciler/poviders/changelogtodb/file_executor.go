package changelogtodb

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/thegorangers/migraine/internal/domains"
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
	RecordMigration(ctx context.Context, tag, name, checksum string) error

	// DeleteMigration removes a migration record from the changelog_to_db
	DeleteMigration(ctx context.Context, tag, name string) error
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
func (e *FileMigrationExecutor) ApplyMigration(ctx context.Context, migration *domains.Migration) error {
	// Find the migration file by walking the directory
	fileName := fmt.Sprintf("%s.up.sql", migration.Name)

	filePath, err := findFile(e.migrationDir, fileName)
	if err != nil {
		return fmt.Errorf("failed to find migration file %s: %w", fileName, err)
	}

	// Read SQL content
	content, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read migration file %s: %w", filePath, err)
	}

	sql := string(content)

	// Determine transaction strategy from migration metadata
	inTransaction := migration.ShouldUseTransactionForUp()

	// Execute SQL
	if err := e.dbExecutor.ExecSQL(ctx, sql, inTransaction); err != nil {
		return fmt.Errorf("failed to execute migration: %w", err)
	}

	// Record migration (empty tag for now; tags will be added in Phase 3)
	checksum := ""
	if migration.Hash != nil {
		checksum = migration.Hash.Up
	}

	if err := e.dbExecutor.RecordMigration(ctx, "", migration.Name, checksum); err != nil {
		return fmt.Errorf("failed to record migration: %w", err)
	}

	return nil
}

// RollbackMigration reads and executes .down.sql file
func (e *FileMigrationExecutor) RollbackMigration(ctx context.Context, migration *domains.Migration) error {
	// Find the migration file by walking the directory
	fileName := fmt.Sprintf("%s.down.sql", migration.Name)

	filePath, err := findFile(e.migrationDir, fileName)
	if err != nil {
		return fmt.Errorf("failed to find migration file %s: %w", fileName, err)
	}

	// Read SQL content
	content, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read migration file %s: %w", filePath, err)
	}

	sql := string(content)

	// Determine transaction strategy from migration metadata
	inTransaction := migration.ShouldUseTransactionForDown()

	// Execute SQL
	if err := e.dbExecutor.ExecSQL(ctx, sql, inTransaction); err != nil {
		return fmt.Errorf("failed to execute rollback: %w", err)
	}

	// Remove migration record from changelog_to_db (empty tag for now)
	if err := e.dbExecutor.DeleteMigration(ctx, "", migration.Name); err != nil {
		return fmt.Errorf("failed to delete migration record: %w", err)
	}

	return nil
}

// findFile walks the directory tree to find a file by name
func findFile(root, fileName string) (string, error) {
	var found string

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && info.Name() == fileName {
			found = path

			return filepath.SkipAll
		}

		return nil
	})
	if err != nil {
		return "", err
	}

	if found == "" {
		return "", fmt.Errorf("file %s not found in %s", fileName, root)
	}

	return found, nil
}
