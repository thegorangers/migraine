package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/pkg/errors"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/utils/lock"
	"github.com/thegorangers/migraine/internal/utils/migutils"
	"github.com/thegorangers/migraine/pkg/lint"
)

func (a *App) MigrateUp(ctx context.Context, v *viper.Viper, linter *lint.Linter) error {
	mode, err := a.GetConfigByKey(datastruct.ModeFlag)
	if err != nil {
		return err
	}

	if err := a.Lint(ctx, v, linter); err != nil {
		return errors.WithMessage(err, "on MigrateUp.Lint")
	}

	dbRevisions, err := a.repo.GetMigraineRevisions(ctx)
	if err != nil && !errors.Is(err, datastruct.ErrNoRows) {
		return errors.WithMessage(err, "on MigrateUp.GetMigraineRevisions")
	}

	var lockFileRevisions datastruct.MigraineRevisions
	switch mode {
	case datastruct.ModeChangeSet:
		lockFileRevisions, err = lock.ParseLockFileChangeSets()
	case datastruct.ModePlain:
		lockFileRevisions, err = lock.ParseLockFilePlain()
	default:
		return datastruct.ErrUnexpectedMode
	}

	// if the database is as empty as my neighbour's head:
	if len(dbRevisions) == 0 && len(lockFileRevisions) == 0 {
		// lockfile is empty - just proceed to migrate what we've got there
		if err := a.processUp(ctx, mode, lockFileRevisions); err != nil {
			return errors.WithMessage(err, "on MigrateUp.processUp")
		}
		return nil
	} else if len(dbRevisions) == 0 && len(lockFileRevisions) > 0 {
		// lockfile has entries - that's odd and should be worked out manually
		return errors.WithMessage(datastruct.ErrDbEmptyLockNotEmpty, "on MigrateUp")
	}

	// TODO deep compare revisions

	return a.processUp(ctx, mode, lockFileRevisions)
}

func (a *App) processUp(ctx context.Context, mode string, lockFileRevisions datastruct.MigraineRevisions) error {
	migDir, err := a.GetConfigByKey(datastruct.MigrationsStr)
	if err != nil {
		return err
	}

	lfRevisionsMap := make(datastruct.LfRevisionsMap)
	for _, lfRevision := range lockFileRevisions {
		for _, revisionMigration := range lfRevision.Migrations {
			lfRevisionsMap[fmt.Sprintf("%s %s", revisionMigration.Tag, revisionMigration.Name)] = false
		}
	}

	migrations, err := migutils.GetMigrations(migDir, datastruct.ModeUp)
	if err != nil {
		return err
	}

	migrationsToGo := make(datastruct.MigraineRevisions, 0)
	missedMigrations := make([]string, 0)

	isMapComplete := lfRevisionsMap.IsComplete()
	for _, changeSet := range migrations {
		if isMapComplete {
			migrationsToGo = append(migrationsToGo, changeSet)
			continue
		}
		for _, migration := range changeSet.Migrations {
			migrationPath := fmt.Sprintf("%s/%s/%s", datastruct.MigrationsStr, migration.Tag, migration.Name)
			migrationKey := fmt.Sprintf("%s %s", migration.Tag, migration.Name)

			if !isMapComplete {
				if _, ok := lfRevisionsMap[migrationKey]; !ok {
					missedMigrations = append(missedMigrations, migrationPath)
				} else {
					// TODO validate migration (file hash = revision hash)
					lfRevisionsMap[migrationKey] = true
				}
			}

			isMapComplete = lfRevisionsMap.IsComplete()
		}
	}

	if len(missedMigrations) > 0 {
		for _, missedMigration := range missedMigrations {
			slog.ErrorContext(ctx, "missed migration", slog.String("path", missedMigration))
		}
		return datastruct.ErrMissedMigrations
	}

	if len(migrationsToGo) == 0 {
		slog.Info("no migrations to process")
		return nil
	}

	// TODO process migrations
	for _, changeSet := range migrationsToGo {
		slog.Info("processing change-set", slog.String("tag", changeSet.Tag))
		for _, migration := range changeSet.Migrations {
			// TODO check migration type if we can use a transaction

			if err := a.repo.ExecMigration(ctx, string(migration.Content)); err != nil {
				return err
			}
		}

		lockFileRevisions = append(lockFileRevisions, changeSet)
		a.saveLockFileRevisions(mode, lockFileRevisions)
		if err := a.repo.SaveDbChangeSet(ctx, changeSet); err != nil {
			slog.ErrorContext(ctx, "error saving change-set to db", slog.Any("err", err))
		}
	}

	return nil
}

func (a *App) saveLockFileRevisions(mode string, lockFileRevisions datastruct.MigraineRevisions) {
	var fileSaved bool
	for !fileSaved {
		switch mode {
		case datastruct.ModePlain:
			if err := lockFileRevisions.SavePlain(); err != nil {
				slog.Error("error saving plain lock", slog.Any("err", err))
				continue
			}
			fileSaved = true
		case datastruct.ModeChangeSet:
			if err := lockFileRevisions.SaveChangeSets(); err != nil {
				slog.Error("error saving change-set lock", slog.Any("err", err))
				continue
			}
			fileSaved = true
		}
	}
}
