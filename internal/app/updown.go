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

func (a *App) MigrateUp(ctx context.Context, v *viper.Viper, linter *lint.Linter) error {
	if err := a.CreateInitTable(ctx); err != nil {
		return err
	}

	mode, err := a.GetConfigByKey(datastruct.ModeFlag)
	if err != nil {
		return err
	}

	stopperChangeSet, _ := a.GetConfigByKey(datastruct.ChangeSetFlag)

	if err := a.Lint(ctx, v, linter); err != nil {
		return fmt.Errorf("on MigrateUp.Lint : %w", err)
	}

	dbRevisions, err := a.repo.GetMigraineRevisions(ctx)
	if err != nil && !errors.Is(err, datastruct.ErrNoRows) {
		return fmt.Errorf("on MigrateUp.GetMigraineRevisions : %w", err)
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

	if len(dbRevisions) == 0 && len(lockFileRevisions) > 0 {
		return fmt.Errorf("on MigrateUp : %w", datastruct.ErrDbEmptyLockNotEmpty)
	}

	if len(dbRevisions) != len(lockFileRevisions) {
		return fmt.Errorf("on MigrateUp : %w", datastruct.ErrRevisionDivergence)
	}

	for idx := range len(dbRevisions) {
		if len(dbRevisions[idx].Migrations) != len(lockFileRevisions[idx].Migrations) {
			return fmt.Errorf("on MigrateUp : %w", datastruct.ErrRevisionDivergence)
		}

		for migIdx := range dbRevisions[idx].Migrations {
			if dbRevisions[idx].Migrations[migIdx].Checksum != lockFileRevisions[idx].Migrations[migIdx].Checksum {
				return fmt.Errorf("on MigrateUp : %w", datastruct.ErrRevisionDivergence)
			}
		}
	}

	return a.processUp(ctx, mode, lockFileRevisions, stopperChangeSet)
}

func (a *App) processUp(ctx context.Context, mode string, lockFileRevisions datastruct.MigraineRevisions, stopperChangeSet string) error {
	migDir, err := a.GetConfigByKey(datastruct.MigrationsStr)
	if err != nil {
		return err
	}

	lfRevisionsMap := make(datastruct.LfRevisionsMap)
	lfRevisionsChecksums := make(map[string]string)
	for _, lfRevision := range lockFileRevisions {
		for _, revisionMigration := range lfRevision.Migrations {
			revisionKey := fmt.Sprintf("%s %s", revisionMigration.Tag, revisionMigration.Name)
			lfRevisionsMap[revisionKey] = false
			lfRevisionsChecksums[revisionKey] = revisionMigration.Checksum
		}
	}

	migrations, err := migutils.GetMigrations(migDir, datastruct.ModeUp)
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
			migrationPath := fmt.Sprintf("%s/%s/%s", datastruct.MigrationsStr, migration.Tag, migration.Name)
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
			migrationContent, err := utils.GetFileContent(path.Join(migDir, migration.Tag, migration.Name))
			if err != nil {
				return err
			}
			migrationChecksum := utils.CalcH1(migrationContent)
			changeSet.Migrations[idx].Checksum = migrationChecksum

			isTxQuery := utils.IsTxQuery(string(migrationContent))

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

func (a *App) MigrateDown(ctx context.Context, v *viper.Viper) error {
	// TODO @akalmyk
	return nil
}
