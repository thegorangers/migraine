package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/spf13/afero"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/repositories/goose"
	"github.com/thegorangers/migraine/internal/utils"
	"github.com/thegorangers/migraine/internal/utils/migutils"
	"github.com/thegorangers/migraine/pkg/lint"
)

func (a *App) MigrateFromGoose(ctx context.Context, _ *viper.Viper, _ *lint.Linter) error {
	slog.InfoContext(ctx, "Migrate from goose")

	fs := afero.NewOsFs()

	migDir, err := a.GetStringConfigByKey(consts.DefaultMigrationDir)
	if err != nil {
		return err
	}

	mode, err := a.GetStringConfigByKey(consts.ModeFlag)
	if err != nil {
		return err
	}

	if err := a.migraineRepo.CreateMigraineRevisionsTable(ctx); err != nil {
		return fmt.Errorf("on migrate : on CreateMigraineRevisionsTable : %w", err)
	}

	gooseRevisions, err := a.gooseRepo.GetGooseRevisions(ctx)
	if err != nil {
		return fmt.Errorf("on migrate : on GetGooseRevisions : %w", err)
	}

	gooseMigrationFiles, err := migutils.GetGooseMigrationFilesMap(migDir)
	if err != nil {
		return fmt.Errorf("on migrate : on GetGooseMigrationFiles : %w", err)
	}

	if len(gooseRevisions) != len(gooseMigrationFiles) {
		return fmt.Errorf("goose db revisions and goose migration files counters differ")
	}

	parsedGooseMigrations := make([]map[string]goose.ParsedGooseMigration, 0, len(gooseRevisions))

	for _, gooseRevision := range gooseRevisions {
		revisionVersionID := fmt.Sprintf("%d", gooseRevision.VersionID)
		if _, ok := gooseMigrationFiles[revisionVersionID]; !ok {
			return fmt.Errorf("%s %w", revisionVersionID, consts.ErrGooseRevisionFileMissing)
		}

		parsedGooseMigration, err := migutils.ParseGooseMigrationFile(&goose.ParseGooseMigrationFileParams{
			FileName:          gooseMigrationFiles[revisionVersionID],
			Done:              gooseRevision.IsApplied,
			RevisionVersionID: revisionVersionID,
			MigDir:            migDir,
		})
		if err != nil {
			return err
		}

		parsedGooseMigrations = append(parsedGooseMigrations, parsedGooseMigration)
	}

	css := make(MigraineRevisions, 0, 100)

	for idx, parsedGooseMigration := range parsedGooseMigrations {
		cs, err := createMigraineMigrationFroomGoose(idx, parsedGooseMigration, migDir, mode)
		if err != nil {
			return fmt.Errorf("on migrate : on createMigraineMigrationFroomGoose : %w", err)
		}
		css = append(css, cs)
	}

	if err := moveGooseMigrationFiles(gooseMigrationFiles, migDir, fs); err != nil {
		return fmt.Errorf("on migrate : on moveGooseMigrationFiles : %w", err)
	}

	for _, cs := range css {
		if cs.Done {
			if err := a.migraineRepo.SaveDbChangeSet(ctx, cs); err != nil {
				return fmt.Errorf("on migrate : on SaveDbChangeSet : %w", err)
			}
		}
	}

	switch mode {
	case "change-set":
		if err := css.SaveChangeSets(migDir); err != nil {
			return fmt.Errorf("on migrate : on SaveChangeSets : %w", err)
		}
	case "plain":
		if err := css.SavePlain(migDir); err != nil {
			return fmt.Errorf("on migrate : on SavePlain : %w", err)
		}
	default:
		return fmt.Errorf("unknown mode")
	}

	return nil
}

func createMigraineMigrationFroomGoose(idx int, parsedGooseMigration map[string]goose.ParsedGooseMigration, migDir string, mode string) (
	*ChangeSet, error,
) {
	fs := afero.NewOsFs()

	migName := strconv.Itoa(idx) + "_" + parsedGooseMigration[goose.GooseUP].Name

	csTag := "goose_" + strconv.Itoa(idx) + "_" + migName
	csDir := path.Join(migDir, csTag)

	if mode == "change-set" {
		if err := os.MkdirAll(csDir, os.ModePerm); err != nil {
			return nil, fmt.Errorf("on migrate : failed to create dir: %w", err)
		}
	}

	var contentTemplate string
	switch parsedGooseMigration[goose.GooseUP].IsTx {
	case true:
		contentTemplate = consts.MigrationTemplate
	default:
		contentTemplate = consts.MigrationTemplateNoTx
	}

	cs := &ChangeSet{
		Tag: csTag,
		Migrations: []*Migration{
			{
				Tag:      csTag,
				Name:     migName,
				Checksum: utils.CalcH1([]byte(contentTemplate + parsedGooseMigration[goose.GooseUP].Content)),
			},
		},
		Done: parsedGooseMigration[goose.GooseUP].Done,
	}

	var upPath, downPath string
	switch mode {
	case "change-set":
		upPath = path.Join(csDir, migName+".up.sql")
		downPath = path.Join(csDir, migName+".down.sql")
	case "plain":
		upPath = path.Join(migDir, migName+".up.sql")
		downPath = path.Join(migDir, migName+".down.sql")
	}

	if err := writeMigrationFile(upPath, contentTemplate+parsedGooseMigration[goose.GooseUP].Content, fs); err != nil {
		failClean(csDir, fs)
		return nil, fmt.Errorf("on migrate : %w", err)
	}

	if err := writeMigrationFile(downPath, contentTemplate+parsedGooseMigration[goose.GooseDOWN].Content, fs); err != nil {
		failClean(csDir, fs)
		return nil, fmt.Errorf("on migrate : %w", err)
	}

	return cs, nil
}

func writeMigrationFile(path, content string, aferoFs afero.Fs) error {
	fs := &afero.Afero{Fs: aferoFs}

	if _, err := fs.Stat(path); err == nil {
		return fmt.Errorf("file '%s' already exists", path)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat error for file %s: %w", path, err)
	}

	if err := fs.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("failed to create file %s: %w", path, err)
	}

	return nil
}

func failClean(path string, fs afero.Fs) {
	_ = fs.RemoveAll(path)
}

func moveGooseMigrationFiles(files map[string]string, migDir string, aferoFs afero.Fs) error {
	fs := &afero.Afero{Fs: aferoFs}

	if err := os.MkdirAll(goose.GooseMovedDirName, os.ModePerm); err != nil {
		return fmt.Errorf("failed to create goose migration dir: %w", err)
	}

	for _, file := range files {
		if err := fs.Rename(file, strings.Replace(file, migDir+"/", goose.GooseMovedDirName+"/", 1)); err != nil {
			return err
		}
	}

	return nil
}
