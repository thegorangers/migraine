package database

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/thegorangers/migraine/internal/datasource/revisions"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/downsource"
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
	// plan holds the down migrations resolved for a whole rollback set by
	// PlanRollback, so the set is served from one source or refused.
	plan map[string]downsource.Resolved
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

	snapshot, err := p.repo.GetDownSQL(ctx, tag, migration.Name)
	if err != nil {
		return fmt.Errorf("failed to get down_sql for migration %s: %w", migration.Name, err)
	}

	// The archived catalogue holds the reviewed file; the snapshot was frozen
	// when the migration was applied. Either way, text that runs no statements
	// is refused — executing it would retire the revision record and report
	// success with the schema untouched.
	resolved, err := p.resolveDown(migration.Name, snapshot)
	if err != nil {
		return err
	}

	// Which source answered is INFO, not DEBUG: during an incident the first
	// question about a rollback is whether it ran the reviewed file from the
	// archived catalogue or the copy frozen in the database when the migration
	// was applied. Logs at DEBUG are not on in a migration Job.
	p.logger.InfoContext(ctx, "Executing rollback migration",
		"name", migration.Name, "source", resolved.Origin)

	// A fallback taken for an unexpected reason has to be visible: an archive
	// that is present but unreadable degrades to the recorded copy exactly
	// like an archive that was never mounted, and only one of those is fine.
	if resolved.Note != "" {
		p.logger.WarnContext(ctx, "Fell back to the recorded down migration",
			"name", migration.Name, "reason", resolved.Note)
	}

	if err := p.repo.RollbackMigrationFromFile(ctx, tag, migration, resolved.SQL); err != nil {
		return fmt.Errorf("failed to rollback migration: %w", err)
	}

	p.logger.InfoContext(ctx, "Migration rolled back successfully", "name", migration.Name)

	return nil
}

// resolveDown picks the down migration for name, honouring a plan made for
// the whole rollback set when one exists.
func (p *StateProvider) resolveDown(name, snapshot string) (downsource.Resolved, error) {
	if planned, ok := p.plan[name]; ok {
		return planned, nil
	}

	return downsource.Resolve(p.opts.historyDir, name, snapshot)
}

// PlanRollback resolves the whole rollback set up front so that a catalogue
// covering only part of it is refused before anything is executed, rather
// than discovered halfway through.
func (p *StateProvider) PlanRollback(
	ctx context.Context, tag string, migrations []*domains.Migration, allowMixedSources bool,
) error {
	requests := make([]downsource.Request, 0, len(migrations))

	for _, m := range migrations {
		if m == nil {
			continue
		}

		snapshot, err := p.repo.GetDownSQL(ctx, tag, m.Name)
		if err != nil {
			return fmt.Errorf("failed to get down_sql for migration %s: %w", m.Name, err)
		}

		requests = append(requests, downsource.Request{Name: m.Name, Snapshot: snapshot})
	}

	plan, err := downsource.ResolveAll(p.opts.historyDir, requests, allowMixedSources)
	if err != nil {
		return err
	}

	p.plan = plan

	return nil
}
