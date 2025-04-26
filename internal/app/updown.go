package app

import (
	"context"
	"log/slog"

	"github.com/pkg/errors"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/utils/lock"
	"github.com/thegorangers/migraine/internal/utils/migrations"
	"github.com/thegorangers/migraine/pkg/lint"
)

func (a *App) MigrateUp(ctx context.Context, v *viper.Viper, linter *lint.Linter) error {
	if err := a.Lint(ctx, v, linter); err != nil {
		return errors.WithMessage(err, "on MigrateUp.Lint")
	}

	// TODO change to all db revisions and get the last from them (for deep analyze revisions history on pre-construct)
	lastDbRevision, err := a.repo.GetMigraineRevisions(ctx)
	if err != nil && !errors.Is(err, datastruct.ErrNoRows) {
		return errors.WithMessage(err, "on MigrateUp.GetMigraineRevisions")
	}

	lockFileLines, err := lock.ReadLockFile(ctx)
	if err != nil {
		return errors.WithMessage(err, "on MigrateUp.ReadLockFile")
	}

	// if the database is as empty as my neighbour's head:
	if lastDbRevision == nil && len(lockFileLines) == 0 {
		// lockfile is empty - just proceed to migrate what we've got there
		if err := a.processUp(ctx); err != nil {
			return errors.WithMessage(err, "on MigrateUp.processUp")
		}
		return nil
	} else if lastDbRevision == nil && len(lockFileLines) > 0 {
		// 2 - lockfile has entries - that's odd and has to be worked out manually
		return errors.WithMessage(datastruct.ErrDbEmptyLockNotEmpty, "on MigrateUp")
	}

	// TODO construct lastLockFileRevisions get the last one from them (for deep analyze revisions history on pre-construct)
	lockFileLastRevision, err := a.getLockfileLastRevision()
	if err != nil {
		return errors.WithMessage(err, "on MigrateUp.getLockfileLastRevision")
	}
	if a.compareRevisions(lastDbRevision, lockFileLastRevision) {
		if err := a.processUp(ctx); err != nil {
			return errors.WithMessage(err, "on MigrateUp.processUp")
		}
	}

	return nil
}

func (a *App) processUp(ctx context.Context) error {
	mode, err := a.GetConfigByKey(datastruct.ModeStr)
	if err != nil {
		return err
	}
	migDir, err := a.GetConfigByKey(datastruct.MigrationsStr)
	if err != nil {
		return err
	}

	switch mode {
	case datastruct.ModePlain:
		return a.processUpPlain(ctx, migDir)
	case datastruct.ModeChangeSet:
		return a.processUpChangeSet(ctx, migDir)
	}

	return datastruct.ErrUnexpectedMode
}

func (a *App) processUpChangeSet(_ context.Context, migDir string) error {
	// TODO
	_ = migDir

	return nil
}

func (a *App) processUpPlain(_ context.Context, migDir string) error {
	migrationsFiles, err := migrations.GetMigrationsFiles(migDir)
	if err != nil {
		return err
	}

	for _, migrationFile := range migrationsFiles {
		slog.Info(migrationFile)
		// TODO
	}

	return nil
}

func (a *App) getLockfileLastRevision() (*datastruct.Revision, error) {
	// TODO
	return nil, nil
}

func (a *App) compareRevisions(dbRevision, lockfileRevision *datastruct.Revision) bool {
	return dbRevision.ID == lockfileRevision.ID &&
		dbRevision.Tag == lockfileRevision.Tag &&
		dbRevision.Name == lockfileRevision.Name &&
		dbRevision.Checksum == lockfileRevision.Checksum &&
		dbRevision.Version == lockfileRevision.Version &&
		dbRevision.CreatedAt.Equal(lockfileRevision.CreatedAt) &&
		dbRevision.DeletedAt.Equal(lockfileRevision.DeletedAt)
}
