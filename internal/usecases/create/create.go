package create

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/utils"
)

const (
	yamlIndent                = 2
	migrationTemplate         = "-- SQL migration goes here\n"
	migrationFileMode         = 0o644
	migrationChangeSetDirMode = 0o755
)

// UseCase handles creation of new migration files.
type UseCase struct {
	opts options
}

// New creates a new create use case.
func New(opts ...Option) *UseCase {
	o := defaultOptions()
	for _, opt := range opts {
		opt.apply(&o)
	}

	return &UseCase{
		opts: o,
	}
}

// Execute creates a new migration file and updates the changelog.
func (uc *UseCase) Execute(ctx context.Context) error {
	if uc.opts.migrationName == datastruct.EmptyString {
		return fmt.Errorf("migration name cannot be empty")
	}

	changeSetDir := filepath.Join(uc.opts.migrationDir, uc.opts.targetChangeSet)
	if err := os.MkdirAll(changeSetDir, migrationChangeSetDirMode); err != nil {
		return fmt.Errorf("failed to create change-set directory: %w", err)
	}

	if err := uc.validateChangeSet(); err != nil {
		return err
	}

	upFilePath := filepath.Join(changeSetDir, uc.opts.migrationName+".up.sql")
	if err := uc.createMigrationFile(upFilePath); err != nil {
		return err
	}

	downFilePath := filepath.Join(changeSetDir, uc.opts.migrationName+".down.sql")
	if err := uc.createMigrationFile(downFilePath); err != nil {
		return err
	}

	uc.opts.logger.InfoContext(ctx, "Created migration files", "up", upFilePath, "down", downFilePath)

	if err := uc.updateChangelog(ctx, upFilePath, downFilePath); err != nil {
		return fmt.Errorf("failed to update changelog: %w", err)
	}

	uc.opts.logger.InfoContext(ctx, "Migration created successfully",
		datastruct.NameFlag, uc.opts.migrationName,
		datastruct.ChangeSetFlag, uc.opts.targetChangeSet,
	)

	return nil
}

// validateChangeSet checks if the change-set is already applied.
func (uc *UseCase) validateChangeSet() error {
	if _, err := new(domains.Changelog).ReadFrom(filepath.Join(uc.opts.migrationDir, uc.opts.changelogFile)); err != nil {
		if os.IsNotExist(err) {
			return nil
		}

		return fmt.Errorf("failed to read changelog: %w", err)
	}

	return nil
}

// createMigrationFile creates a single migration file.
func (uc *UseCase) createMigrationFile(path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("file '%s' already exists", path)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat error for file %s: %w", path, err)
	}

	if err := os.WriteFile(path, []byte(migrationTemplate), migrationFileMode); err != nil {
		return fmt.Errorf("failed to create file %s: %w", path, err)
	}

	return nil
}

func (uc *UseCase) updateChangelog(ctx context.Context, upFilePath, downFilePath string) error {
	changelog, err := new(domains.Changelog).ReadFrom(filepath.Join(uc.opts.migrationDir, uc.opts.changelogFile))

	switch {
	case os.IsNotExist(err):
		changelog = &domains.Changelog{}
	case err != nil:
		return err
	}

	// TODO есть подозрение, что хэши при создании не нужны
	upHash, err := utils.CalcH1ByPath(upFilePath)
	if err != nil {
		return fmt.Errorf("failed to calculate hash for up file: %w", err)
	}

	downHash, err := utils.CalcH1ByPath(downFilePath)
	if err != nil {
		return fmt.Errorf("failed to calculate hash for down file: %w", err)
	}

	migration := &domains.Migration{
		Type: domains.MigrationTypeSQL,
		Name: uc.opts.migrationName,
		Hash: &domains.MigrationHash{
			Up:   upHash,
			Down: downHash,
		},
	}

	changelog.Revisions = changelog.Revisions.Add(uc.opts.targetChangeSet, migration)

	if _err := changelog.WriteTo(filepath.Join(uc.opts.migrationDir, uc.opts.changelogFile)); _err != nil {
		return _err
	}

	uc.opts.logger.InfoContext(ctx, "Updated changelog", "file", filepath.Join(uc.opts.migrationDir, uc.opts.changelogFile))

	return nil
}
