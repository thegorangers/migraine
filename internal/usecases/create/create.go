package create

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/domains"
)

const (
	migrationTemplate = "-- SQL migration goes here\n"
	migrationFileMode = 0o644
	migrationDirMode  = 0o755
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
	if uc.opts.migrationName == "" {
		return errors.New("migration name cannot be empty")
	}

	counter, width, err := nextCounter(uc.opts.migrationDir)
	if err != nil {
		return err
	}

	fullName := conventionalName(counter, width, uc.opts.migrationName)

	// Destination: the release directory named by VERSION, unless --folder
	// says otherwise. --folder stays the manual override it always was; a
	// catalogue without a VERSION file keeps its files at the root.
	folder := uc.opts.folder
	if folder == "" {
		folder, err = versionDir(uc.opts.migrationDir)
		if err != nil {
			return err
		}
	}

	targetDir := uc.opts.migrationDir
	if folder != "" {
		targetDir = filepath.Join(uc.opts.migrationDir, folder)
	}

	err = os.MkdirAll(targetDir, migrationDirMode)
	if err != nil {
		return fmt.Errorf("failed to create migration directory: %w", err)
	}

	upFilePath := filepath.Join(targetDir, fullName+".up.sql")

	err = uc.createMigrationFile(upFilePath, migrationTemplate)
	if err != nil {
		return err
	}

	// The down file starts empty rather than templated. A placeholder comment
	// is indistinguishable from a real rollback further down the line: apply
	// snapshots the file into the database, and a rollback then "succeeds" by
	// executing a comment and deleting the revision row — schema untouched,
	// record gone. An empty file is honestly empty.
	downFilePath := filepath.Join(targetDir, fullName+".down.sql")

	err = uc.createMigrationFile(downFilePath, "")
	if err != nil {
		return err
	}

	uc.opts.logger.InfoContext(ctx, "Created migration files", "up", upFilePath, "down", downFilePath)

	err = uc.updateChangelog(ctx, fullName)
	if err != nil {
		return fmt.Errorf("failed to update changelog: %w", err)
	}

	uc.opts.logger.InfoContext(ctx, "Migration created successfully",
		consts.NameFlag, fullName,
	)

	return nil
}

// createMigrationFile creates a single migration file.
func (uc *UseCase) createMigrationFile(path, content string) error {
	_, err := os.Stat(path)
	if err == nil {
		return fmt.Errorf("file '%s' already exists", path)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat error for file %s: %w", path, err)
	}

	err = os.WriteFile(path, []byte(content), migrationFileMode)
	if err != nil {
		return fmt.Errorf("failed to create file %s: %w", path, err)
	}

	return nil
}

func (uc *UseCase) updateChangelog(ctx context.Context, name string) error {
	changelog, err := new(domains.Changelog).ReadFrom(filepath.Join(uc.opts.migrationDir, uc.opts.changelogFile))

	switch {
	case os.IsNotExist(err):
		changelog = &domains.Changelog{Version: "", Revisions: nil}
	case err != nil:
		return err
	}

	changelog.Add(name)

	_err := changelog.WriteTo(filepath.Join(uc.opts.migrationDir, uc.opts.changelogFile))
	if _err != nil {
		return _err
	}

	uc.opts.logger.InfoContext(ctx, "Updated changelog",
		"file", filepath.Join(uc.opts.migrationDir, uc.opts.changelogFile))

	return nil
}
