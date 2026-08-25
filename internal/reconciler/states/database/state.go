package database

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/sqltext"
	"github.com/thegorangers/migraine/internal/utils"
)

// RevisionRepository interface for getting revisions from database
type RevisionRepository interface {
	revisions.DBTX
	GetRevisions(ctx context.Context) (*domains.Changelog, error)
	GetRevisionsNewerThanTag(ctx context.Context, tag string) ([]*domains.Migration, error)
	GetDownSQL(ctx context.Context, tag, name string) (string, error)
	ApplyMigrationFromFile(ctx context.Context, tag string, migration *domains.Migration, sqlContent, downSQL string) error
	RollbackMigrationFromFile(ctx context.Context, tag string, migration *domains.Migration, sqlContent string) error
}

// StateProvider provides state from database (migraine_revisions table)
type StateProvider struct {
	repo         RevisionRepository
	migrationDir string
	logger       *slog.Logger
	opts         options
}

// NewStateProvider creates provider for database state
func NewStateProvider(
	repo RevisionRepository,
	migrationDir string,
	logger *slog.Logger,
	opts ...Option,
) *StateProvider {
	o := defaultOptions()
	for _, opt := range opts {
		opt.apply(&o)
	}

	if logger == nil {
		logger = slog.Default()
	}

	return &StateProvider{
		repo:         repo,
		migrationDir: migrationDir,
		logger:       logger,
		opts:         o,
	}
}

// GetState retrieves migration state from database
func (p *StateProvider) GetState(ctx context.Context) (*domains.Changelog, error) {
	return p.repo.GetRevisions(ctx)
}

// GetRevisionsNewerThanTag implements reconciler.TagQueryProvider
func (p *StateProvider) GetRevisionsNewerThanTag(ctx context.Context, tag string) ([]*domains.Migration, error) {
	return p.repo.GetRevisionsNewerThanTag(ctx, tag)
}

// WriteState applies changes to database by comparing with current state
func (p *StateProvider) WriteState(ctx context.Context, desired *domains.Changelog) error {
	// This would require a full reconciliation logic
	// For now, this is a placeholder that should not be used directly
	// The actual write operations happen through ApplyMigration/RollbackMigration
	return fmt.Errorf("WriteState not implemented - use ApplyMigration/RollbackMigration instead")
}

// ApplyMigration reads and executes .up.sql file, stores .down.sql in DB
// This implements reconciler.MigrationExecutor interface
func (p *StateProvider) ApplyMigration(ctx context.Context, tag string, migration *domains.Migration) error {
	p.logger.DebugContext(ctx, "Reading migration file", "name", migration.Name, "type", "up")

	// Find the migration file by walking the directory
	fileName := fmt.Sprintf("%s.up.sql", migration.Name)

	filePath, err := utils.FindFile(p.migrationDir, fileName)
	if err != nil {
		return fmt.Errorf("failed to find migration file %s: %w", fileName, err)
	}

	// Read SQL content
	content, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read migration file %s: %w", filePath, err)
	}

	// Best-effort read of .down.sql for storage in DB
	downSQL := ""
	downFileName := fmt.Sprintf("%s.down.sql", migration.Name)

	downFilePath, findErr := utils.FindFile(p.migrationDir, downFileName)
	if findErr == nil {
		downContent, readErr := os.ReadFile(downFilePath)
		if readErr == nil {
			downSQL = string(downContent)
		}
	}

	p.logger.DebugContext(ctx, "Executing migration", "name", migration.Name)

	// Delegate to repository with deploy tag
	if err := p.repo.ApplyMigrationFromFile(ctx, tag, migration, string(content), downSQL); err != nil {
		return fmt.Errorf("failed to apply migration: %w", err)
	}

	p.logger.InfoContext(ctx, "Migration applied successfully", "name", migration.Name)

	return nil
}

// RollbackMigration retrieves down_sql from DB and executes it
// This implements reconciler.MigrationExecutor interface
func (p *StateProvider) RollbackMigration(ctx context.Context, tag string, migration *domains.Migration) error {
	p.logger.DebugContext(ctx, "Retrieving down_sql from database", "name", migration.Name)

	downSQL, err := p.repo.GetDownSQL(ctx, tag, migration.Name)
	if err != nil {
		return fmt.Errorf("failed to get down_sql for migration %s: %w", migration.Name, err)
	}

	// Rows written before placeholders were rejected at insert time still hold
	// comment-only text; treating it as a rollback would execute the comment,
	// retire the revision and report success with the schema untouched.
	if !sqltext.HasStatements(downSQL) {
		return fmt.Errorf(
			"migration %s has no rollback: its down migration contains no statements", migration.Name,
		)
	}

	p.logger.DebugContext(ctx, "Executing rollback migration", "name", migration.Name)

	if err := p.repo.RollbackMigrationFromFile(ctx, tag, migration, downSQL); err != nil {
		return fmt.Errorf("failed to rollback migration: %w", err)
	}

	p.logger.InfoContext(ctx, "Migration rolled back successfully", "name", migration.Name)

	return nil
}
