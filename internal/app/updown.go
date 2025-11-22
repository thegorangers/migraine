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
	lockFileRevisions datastruct.MigraineRevisions
	mode              datastruct.Mode
}

func (a *App) MigrateUp(ctx context.Context, v *viper.Viper, linter *lint.Linter) error {
	pmr, err := a.PrepareForMigration(ctx, v, linter)
	if err != nil {
		return err
	}

	return a.processUp(ctx, pmr.mode, pmr.lockFileRevisions)
}

func (a *App) processUp(ctx context.Context, mode datastruct.Mode, lockFileRevisions datastruct.MigraineRevisions) error {
	migDir, err := a.GetStringConfigByKey(datastruct.DefaultMigrationDir)
	if err != nil {
		return err
	}

	stopperChangeSet, _ := a.GetStringConfigByKey(datastruct.ChangeSetFlag)

	changeSetsToGo := make(datastruct.MigraineRevisions, 0)

	for _, changeSet := range lockFileRevisions {
		csHashSource := ""

		if !changeSet.Done {
			changeSetsToGo = append(changeSetsToGo, changeSet)
		} else {
			registeredMigrations := make([]string, 0, len(changeSet.Migrations))

			for _, migration := range changeSet.Migrations {
				csHashSource += migration.Name
				var migrationPath string
				switch mode {
				case datastruct.ModeChangeSet:
					migrationPath = path.Join(migDir, migration.Tag, migration.Name+"."+datastruct.ModeUp+".sql")
					registeredMigrations = append(registeredMigrations, migration.Name+"."+datastruct.ModeUp+".sql")
				case datastruct.ModePlain:
					migrationPath = path.Join(migDir, migration.Name+"."+datastruct.ModeUp+".sql")
				}

				migrationContent, err := utils.GetFileContent(migrationPath)
				if err != nil {
					return err
				}
				migrationChecksum := utils.CalcH1(migrationContent)

				if migrationChecksum != migration.Checksum {
					return fmt.Errorf("%s : %w", migrationPath, datastruct.ErrUnexpectedChecksum)
				}
			}

			if mode == datastruct.ModeChangeSet {
				if changeSet.Checksum != utils.CalcH1([]byte(csHashSource)) {
					return fmt.Errorf("%s : %w", changeSet.Tag, datastruct.ErrUnexpectedChangeSetChecksum)
				}

				migrationFiles, err := migutils.DirectoryMigrationsList(path.Join(migDir, changeSet.Tag), datastruct.ModeUp)
				if err != nil {
					return err
				}

				diff := utils.SliceDiff(migrationFiles, registeredMigrations)
				if len(diff) > 0 {
					for _, missed := range diff {
						slog.ErrorContext(ctx, "missed migration", slog.String("path", path.Join(migDir, changeSet.Tag, missed)))
					}
					return datastruct.ErrMissedMigrations
				}
			}

		}

		if strings.ToLower(changeSet.Tag) == strings.ToLower(stopperChangeSet) {
			break
		}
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
				migrationPath = path.Join(migDir, migration.Tag, migration.Name+"."+datastruct.ModeUp+".sql")
			case datastruct.ModePlain:
				migrationPath = path.Join(migDir, migration.Name+"."+datastruct.ModeUp+".sql")
			}

			migrationContent, err := utils.GetFileContent(migrationPath)
			if err != nil {
				return err
			}
			migrationChecksum := utils.CalcH1(migrationContent)
			changeSet.Migrations[idx].Checksum = migrationChecksum

			var isTxQuery bool
			if strings.HasPrefix(string(migrationContent), datastruct.MigrationTemplate) {
				isTxQuery = true
			}

			slog.InfoContext(ctx, "processing migration", slog.String("name", migration.Name))
			if err := a.migraineRepo.ExecMigration(ctx, string(migrationContent), isTxQuery); err != nil {
				return err
			}
		}

		changeSet.Done = true

		err := a.migraineRepo.SaveDbChangeSet(ctx, changeSet)
		if err != nil {
			return err
		} else {
			lock.SaveLockFileRevisions(datastruct.Mode(mode), lockFileRevisions, migDir)
		}
	}

	return nil
}

func (a *App) MigrateDown(ctx context.Context, v *viper.Viper, linter *lint.Linter) error {
	pmr, err := a.PrepareForMigration(ctx, v, linter)
	if err != nil {
		return err
	}

	return a.processDown(ctx, datastruct.Mode(pmr.mode), pmr.lockFileRevisions)
}

func (a *App) processDown(ctx context.Context, mode datastruct.Mode, lockFileRevisions datastruct.MigraineRevisions) error {
	migDir, err := a.GetStringConfigByKey(datastruct.DefaultMigrationDir)
	if err != nil {
		return err
	}

	stopperChangeSet, _ := a.GetStringConfigByKey(datastruct.ChangeSetFlag)

	if len(lockFileRevisions) == 0 {
		slog.InfoContext(ctx, "no migrations to rollback")
		return nil
	}

	idx := len(lockFileRevisions) - 1
	for idx >= 0 {
		lockFileRevision := lockFileRevisions[idx]
		if !lockFileRevision.Done {
			idx--
			continue
		}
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
				migrationPath = path.Join(migDir, migration.Tag, migration.Name+".down.sql")
			case datastruct.ModePlain:
				migrationPath = path.Join(migDir, migration.Name+".down.sql")
			}
			migrationContent, err := utils.GetFileContent(migrationPath)
			if err != nil {
				return err
			}

			// TODO линтер сделает пометку в changelog @Apologiz
			isTxQuery := true

			slog.InfoContext(ctx, "rolling back migration", slog.String("name", migration.Name))
			if err := a.migraineRepo.ExecMigration(ctx, string(migrationContent), isTxQuery); err != nil {
				return err
			}

			migIdx--
		}

		lockFileRevisions[idx].Done = false

		idx--

		err := a.migraineRepo.DeleteDbChangeSet(ctx, lockFileRevision.Tag)
		if err != nil {
			return err
		} else {
			lock.SaveLockFileRevisions(mode, lockFileRevisions, migDir)
		}
	}

	return nil
}

func (a *App) PrepareForMigration(ctx context.Context, v *viper.Viper, linter *lint.Linter) (*PrepareMigrationResult, error) {
	migDir, err := a.GetStringConfigByKey(datastruct.DefaultMigrationDir)
	if err != nil {
		return nil, err
	}

	if err := a.CreateInitTable(ctx); err != nil {
		return nil, err
	}

	mode, err := a.GetStringConfigByKey(datastruct.ModeFlag)
	if err != nil {
		return nil, err
	}

	if a.GetBoolConfigByKey(datastruct.StrictFlag) {
		if err := a.Lint(ctx, v, linter); err != nil {
			return nil, fmt.Errorf("on PrepareForMigration.Lint : %w", err)
		}
	}

	dbRevisions, err := a.migraineRepo.GetMigraineRevisions(ctx)
	if err != nil && !errors.Is(err, datastruct.ErrNoRows) {
		return nil, fmt.Errorf("on PrepareForMigration.GetMigraineRevisions : %w", err)
	}

	var lockFileRevisions datastruct.MigraineRevisions
	switch datastruct.Mode(mode) {
	case datastruct.ModeChangeSet:
		lockFileRevisions, err = lock.ParseLockFileChangeSets(migDir)
	case datastruct.ModePlain:
		lockFileRevisions, err = lock.ParseLockFilePlain(migDir)
	default:
		return nil, datastruct.ErrUnexpectedMode
	}

	lenDoneChangeSets := 0
	for _, lfcs := range lockFileRevisions {
		if lfcs.Done {
			lenDoneChangeSets++
		}
	}

	if len(dbRevisions) == 0 && lenDoneChangeSets > 0 {
		return nil, fmt.Errorf("on PrepareForMigration : %w", datastruct.ErrDbEmptyLockNotEmpty)
	}

	if len(dbRevisions) != lenDoneChangeSets {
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
		mode:              datastruct.Mode(mode),
		lockFileRevisions: lockFileRevisions,
	}, nil
}
