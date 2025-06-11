package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"strings"

	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/utils"
	"github.com/thegorangers/migraine/internal/utils/lock"
	"github.com/thegorangers/migraine/internal/utils/migutils"
	"github.com/thegorangers/migraine/pkg/lint"
)

type PrepareMigrationResult struct {
	stopperChangeSet  string
	lockFileRevisions datastruct.MigraineRevisions
	mode              string
}

func (a *App) MigrateUp(ctx context.Context, v *viper.Viper, linter *lint.Linter) error {
	pmr, err := a.PrepareForMigration(ctx, v, linter)
	if err != nil {
		return err
	}

	return a.processUp(ctx, pmr.mode, pmr.lockFileRevisions)
}

func (a *App) processUp(ctx context.Context, mode string, lockFileRevisions datastruct.MigraineRevisions) error {
	migDir, err := a.GetConfigByKey(datastruct.MigrationsStr)
	if err != nil {
		return err
	}

	stopperChangeSet, _ := a.GetConfigByKey(datastruct.ChangeSetFlag)

	lfRevisionsMap := make(datastruct.LfRevisionsMap)
	lfRevisionsChecksums := make(map[string]string)
	for _, lfRevision := range lockFileRevisions {
		for _, revisionMigration := range lfRevision.Migrations {
			revisionKey := fmt.Sprintf("%s %s", revisionMigration.Tag, revisionMigration.Name)
			lfRevisionsMap[revisionKey] = false
			lfRevisionsChecksums[revisionKey] = revisionMigration.Checksum
		}
	}

	migrations, err := migutils.GetMigrations(migDir, datastruct.ModeUp, mode)
	if err != nil {
		return err
	}

	changeSetsToGo := make(datastruct.MigraineRevisions, 0)
	missedMigrations := make([]string, 0)

	isMapComplete := lfRevisionsMap.IsComplete()
	for _, changeSet := range migrations {
		if isMapComplete {
			changeSetsToGo = append(changeSetsToGo, changeSet)

			if strings.ToLower(changeSet.Tag) == strings.ToLower(stopperChangeSet) {
				break
			}

			continue
		}

		for _, migration := range changeSet.Migrations {
			var migrationPath string
			switch mode {
			case datastruct.ModeChangeSet:
				migrationPath = fmt.Sprintf("%s/%s/%s", migDir, migration.Tag, migration.Name)
			case datastruct.ModePlain:
				migrationPath = fmt.Sprintf("%s/%s", migDir, migration.Name)
			}
			migrationKey := fmt.Sprintf("%s %s", migration.Tag, migration.Name)

			if !isMapComplete {
				if _, ok := lfRevisionsMap[migrationKey]; !ok {
					missedMigrations = append(missedMigrations, migrationPath)
				} else {
					migrationContent, err := utils.GetFileContent(migrationPath)
					if err != nil {
						return err
					}
					migrationChecksum := utils.CalcH1(migrationContent)

					if lfRevisionsChecksums[migrationKey] != migrationChecksum {
						return fmt.Errorf("%s : %w", migrationPath, datastruct.ErrUnexpectedChecksum)
					}

					lfRevisionsMap[migrationKey] = true
				}
			} else {
				changeSetsToGo = append(changeSetsToGo, &datastruct.ChangeSet{
					Tag: migration.Tag,
					Migrations: []*datastruct.Migration{
						{
							Tag:  migration.Tag,
							Name: migration.Name,
						},
					},
				})
			}

			isMapComplete = lfRevisionsMap.IsComplete()
		}

		if strings.ToLower(changeSet.Tag) == strings.ToLower(stopperChangeSet) {
			break
		}
	}

	if len(missedMigrations) > 0 {
		for _, missedMigration := range missedMigrations {
			slog.ErrorContext(ctx, "missed migration", slog.String("path", missedMigration))
		}
		return datastruct.ErrMissedMigrations
	}

	if len(changeSetsToGo) == 0 {
		slog.InfoContext(ctx, "no migrations to process")
		return nil
	}

	for _, changeSet := range changeSetsToGo {
		slog.InfoContext(ctx, "processing change-set", slog.String("tag", changeSet.Tag))
		for idx, migration := range changeSet.Migrations {
			var migrationPath string
			switch mode {
			case datastruct.ModeChangeSet:
				migrationPath = fmt.Sprintf("%s/%s/%s", migDir, migration.Tag, migration.Name)
			case datastruct.ModePlain:
				migrationPath = fmt.Sprintf("%s/%s", migDir, migration.Name)
			}

			migrationContent, err := utils.GetFileContent(migrationPath)
			if err != nil {
				return err
			}
			migrationChecksum := utils.CalcH1(migrationContent)
			changeSet.Migrations[idx].Checksum = migrationChecksum

			isTxQuery := utils.IsTxQuery(string(migrationContent))

			slog.InfoContext(ctx, "processing migration", slog.String("name", migration.Name))
			if err := a.repo.ExecMigration(ctx, string(migrationContent), isTxQuery); err != nil {
				return err
			}
		}

		existingChangeSet := false
		for idx, cs := range lockFileRevisions {
			if cs.Tag == changeSet.Tag {
				existingChangeSet = true
				lockFileRevisions[idx].Migrations = append(lockFileRevisions[idx].Migrations, changeSet.Migrations...)
			}
		}
		if !existingChangeSet {
			lockFileRevisions = append(lockFileRevisions, changeSet)
		}

		err := a.repo.SaveDbChangeSet(ctx, changeSet)
		if err != nil {
			return err
		} else {
			a.saveLockFileRevisions(mode, lockFileRevisions)
		}
	}

	return nil
}

func (a *App) MigrateDown(ctx context.Context, v *viper.Viper, linter *lint.Linter) error {
	pmr, err := a.PrepareForMigration(ctx, v, linter)
	if err != nil {
		return err
	}

	return a.processDown(ctx, pmr.mode, pmr.lockFileRevisions)
}

func (a *App) processDown(ctx context.Context, mode string, lockFileRevisions datastruct.MigraineRevisions) error {
	migDir, err := a.GetConfigByKey(datastruct.MigrationsStr)
	if err != nil {
		return err
	}

	stopperChangeSet, _ := a.GetConfigByKey(datastruct.ChangeSetFlag)

	if len(lockFileRevisions) == 0 {
		slog.InfoContext(ctx, "no migrations to rollback")
		return nil
	}

	idx := len(lockFileRevisions) - 1
	for idx >= 0 {
		lockFileRevision := lockFileRevisions[idx]
		if strings.ToLower(lockFileRevision.Tag) == strings.ToLower(stopperChangeSet) {
			break
		}

		slog.InfoContext(ctx, "processing change-set", slog.String("tag", lockFileRevision.Tag))

		migIdx := len(lockFileRevision.Migrations) - 1
		for migIdx >= 0 {
			migration := lockFileRevision.Migrations[migIdx]
			var migrationPath string
			switch mode {
			case datastruct.ModeChangeSet:
				migrationPath = path.Join(migDir, migration.Tag, strings.Replace(migration.Name, ".up.sql", ".down.sql", 1))
			case datastruct.ModePlain:
				migrationPath = path.Join(migDir, strings.Replace(migration.Name, ".up.sql", ".down.sql", 1))
			}
			migrationContent, err := utils.GetFileContent(migrationPath)
			if err != nil {
				return err
			}

			isTxQuery := utils.IsTxQuery(string(migrationContent))

			slog.InfoContext(ctx, "rolling back migration", slog.String("name", migration.Name))
			if err := a.repo.ExecMigration(ctx, string(migrationContent), isTxQuery); err != nil {
				return err
			}

			migIdx--
		}

		lockFileRevisions[idx] = nil

		idx--

		err := a.repo.DeleteDbChangeSet(ctx, lockFileRevision.Tag)
		if err != nil {
			return err
		} else {
			a.saveLockFileRevisions(mode, lockFileRevisions)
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

func (a *App) PrepareForMigration(ctx context.Context, v *viper.Viper, linter *lint.Linter) (*PrepareMigrationResult, error) {
	if err := a.CreateInitTable(ctx); err != nil {
		return nil, err
	}

	mode, err := a.GetConfigByKey(datastruct.ModeFlag)
	if err != nil {
		return nil, err
	}

	if err := a.Lint(ctx, v, linter); err != nil {
		return nil, fmt.Errorf("on PrepareForMigration.Lint : %w", err)
	}

	dbRevisions, err := a.repo.GetMigraineRevisions(ctx)
	if err != nil && !errors.Is(err, datastruct.ErrNoRows) {
		return nil, fmt.Errorf("on PrepareForMigration.GetMigraineRevisions : %w", err)
	}

	var lockFileRevisions datastruct.MigraineRevisions
	switch mode {
	case datastruct.ModeChangeSet:
		lockFileRevisions, err = lock.ParseLockFileChangeSets()
	case datastruct.ModePlain:
		lockFileRevisions, err = lock.ParseLockFilePlain()
	default:
		return nil, datastruct.ErrUnexpectedMode
	}

	if len(dbRevisions) == 0 && len(lockFileRevisions) > 0 {
		return nil, fmt.Errorf("on PrepareForMigration : %w", datastruct.ErrDbEmptyLockNotEmpty)
	}

	if len(dbRevisions) != len(lockFileRevisions) {
		return nil, fmt.Errorf("dbRevisions != lockFileRevisions : %w", datastruct.ErrRevisionDivergence)
	}

	for idx := range len(dbRevisions) {
		if len(dbRevisions[idx].Migrations) != len(lockFileRevisions[idx].Migrations) {
			return nil, fmt.Errorf("dbRevision.Migrations != lockFileRevisions.Migrations : %w", datastruct.ErrRevisionDivergence)
		}

		for migIdx := range dbRevisions[idx].Migrations {
			if dbRevisions[idx].Migrations[migIdx].Checksum != lockFileRevisions[idx].Migrations[migIdx].Checksum {
				return nil, fmt.Errorf("on PrepareForMigration : %w", datastruct.ErrUnexpectedChecksum)
			}
		}
	}

	return &PrepareMigrationResult{
		mode:              mode,
		lockFileRevisions: lockFileRevisions,
	}, nil
}
