package database

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/domains"
)

// RevisionRepository interface for getting revisions from database
type RevisionRepository interface {
	revisions.DBTX
	GetRevisions(ctx context.Context) (*domains.Changelog, error)
	GetRevisionsNewerThanTag(ctx context.Context, tag string) ([]*domains.Migration, error)
	ApplyMigrationFromFile(ctx context.Context, tag string, migration *domains.Migration, sqlContent string) error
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

// ApplyMigration reads and executes .up.sql file
// This implements reconciler.MigrationExecutor interface
func (p *StateProvider) ApplyMigration(ctx context.Context, tag string, migration *domains.Migration) error {
	p.logger.DebugContext(ctx, "Reading migration file", "name", migration.Name, "type", "up")

	// Find the migration file by walking the directory
	fileName := fmt.Sprintf("%s.up.sql", migration.Name)

	filePath, err := findFile(p.migrationDir, fileName)
	if err != nil {
		return fmt.Errorf("failed to find migration file %s: %w", fileName, err)
	}

	// Read SQL content
	content, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read migration file %s: %w", filePath, err)
	}

	p.logger.DebugContext(ctx, "Executing migration", "name", migration.Name)

	// Delegate to repository with deploy tag
	if err := p.repo.ApplyMigrationFromFile(ctx, tag, migration, string(content)); err != nil {
		return fmt.Errorf("failed to apply migration: %w", err)
	}

	p.logger.InfoContext(ctx, "Migration applied successfully", "name", migration.Name)

	return nil
}

// RollbackMigration reads and executes .down.sql file
// This implements reconciler.MigrationExecutor interface
func (p *StateProvider) RollbackMigration(ctx context.Context, tag string, migration *domains.Migration) error {
	p.logger.DebugContext(ctx, "Reading rollback migration file", "name", migration.Name, "type", "down")

	// Find the migration file by walking the directory
	fileName := fmt.Sprintf("%s.down.sql", migration.Name)

	filePath, err := findFile(p.migrationDir, fileName)
	if err != nil {
		return fmt.Errorf("failed to find migration file %s: %w", fileName, err)
	}

	// Read SQL content
	content, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read migration file %s: %w", filePath, err)
	}

	p.logger.DebugContext(ctx, "Executing rollback migration", "name", migration.Name)

	// Delegate to repository with deploy tag
	if err := p.repo.RollbackMigrationFromFile(ctx, tag, migration, string(content)); err != nil {
		return fmt.Errorf("failed to rollback migration: %w", err)
	}

	p.logger.InfoContext(ctx, "Migration rolled back successfully", "name", migration.Name)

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
