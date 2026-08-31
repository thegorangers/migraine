package goose

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/spf13/afero"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	gooserepo "github.com/thegorangers/migraine/internal/repositories/goose"
	"github.com/thegorangers/migraine/internal/utils"
	"github.com/thegorangers/migraine/internal/utils/migutils"
)

const (
	filePermissions    = 0o644
	initialCSSCapacity = 100
)

// migraineRepository is the subset of migraine.Repo methods needed for goose migration.
type migraineRepository interface {
	CreateMigraineRevisionsTable(ctx context.Context) error
	RecordMigration(ctx context.Context, tag, name, checksum, downSQL string) error
}

// gooseRepository is the subset of goose.Repo methods needed for goose migration.
type gooseRepository interface {
	GetGooseRevisions(ctx context.Context) ([]*gooserepo.Revision, error)
}

// gooseMigration represents a single migration entry converted from goose.
type gooseMigration struct {
	Tag      string
	Name     string
	Checksum string
	Done     bool
}

func migrateFromGoose(
	ctx context.Context,
	v *viper.Viper,
	migraineRepo migraineRepository,
	gooseRepo gooseRepository,
) error {
	slog.InfoContext(ctx, "Migrate from goose")

	fs := afero.NewOsFs()

	migDir := v.GetString(consts.DefaultMigrationDir)
	if migDir == "" {
		return fmt.Errorf("config key %s not found", consts.DefaultMigrationDir)
	}

	var err error

	err = migraineRepo.CreateMigraineRevisionsTable(ctx)
	if err != nil {
		return fmt.Errorf("on migrate : on CreateMigraineRevisionsTable : %w", err)
	}

	gooseRevisions, err := gooseRepo.GetGooseRevisions(ctx)
	if err != nil {
		return fmt.Errorf("on migrate : on GetGooseRevisions : %w", err)
	}

	gooseMigrationFiles, err := migutils.GetGooseMigrationFilesMap(migDir)
	if err != nil {
		return fmt.Errorf("on migrate : on GetGooseMigrationFiles : %w", err)
	}

	if len(gooseRevisions) != len(gooseMigrationFiles) {
		return errors.New("goose db revisions and goose migration files counters differ")
	}

	parsedGooseMigrations := make(
		[]map[string]gooserepo.ParsedGooseMigration, 0, len(gooseRevisions),
	)

	for _, gooseRevision := range gooseRevisions {
		revisionVersionID := strconv.FormatInt(gooseRevision.VersionID, 10)
		if _, ok := gooseMigrationFiles[revisionVersionID]; !ok {
			return fmt.Errorf("%s %w", revisionVersionID, consts.ErrGooseRevisionFileMissing)
		}

		parsedGooseMigration, err := migutils.ParseGooseMigrationFile(
			&gooserepo.ParseGooseMigrationFileParams{
				FileName:          gooseMigrationFiles[revisionVersionID],
				Done:              gooseRevision.IsApplied,
				RevisionVersionID: revisionVersionID,
				MigDir:            migDir,
			},
		)
		if err != nil {
			return err
		}

		parsedGooseMigrations = append(parsedGooseMigrations, parsedGooseMigration)
	}

	migrations := make([]*gooseMigration, 0, initialCSSCapacity)

	for idx, parsedGooseMigration := range parsedGooseMigrations {
		mig, err := createMigraineMigrationFromGoose(idx, parsedGooseMigration, migDir)
		if err != nil {
			return fmt.Errorf("on migrate : on createMigraineMigrationFromGoose : %w", err)
		}

		migrations = append(migrations, mig)
	}

	err = moveGooseMigrationFiles(gooseMigrationFiles, migDir, fs)
	if err != nil {
		return fmt.Errorf("on migrate : on moveGooseMigrationFiles : %w", err)
	}

	for _, mig := range migrations {
		if mig.Done {
			err := migraineRepo.RecordMigration(ctx, mig.Tag, mig.Name, mig.Checksum, "")
			if err != nil {
				return fmt.Errorf("on migrate : on RecordMigration : %w", err)
			}
		}
	}

	// Write changelog
	err = writeChangelog(migDir, migrations)
	if err != nil {
		return fmt.Errorf("on migrate : on writeChangelog : %w", err)
	}

	return nil
}

func createMigraineMigrationFromGoose(
	idx int,
	parsedGooseMigration map[string]gooserepo.ParsedGooseMigration,
	migDir string,
) (*gooseMigration, error) {
	fs := afero.NewOsFs()

	migName := strconv.Itoa(idx) + "_" + parsedGooseMigration[gooserepo.GooseUP].Name

	tag := "goose_" + strconv.Itoa(idx) + "_" + migName

	contentTemplate := consts.MigrationTemplateNoTx

	if parsedGooseMigration[gooserepo.GooseUP].IsTx {
		contentTemplate = consts.MigrationTemplate
	}

	upContent := parsedGooseMigration[gooserepo.GooseUP].Content
	downContent := parsedGooseMigration[gooserepo.GooseDOWN].Content

	mig := &gooseMigration{
		Tag:      tag,
		Name:     migName,
		Checksum: utils.CalcH1([]byte(contentTemplate + upContent)),
		Done:     parsedGooseMigration[gooserepo.GooseUP].Done,
	}

	// Files go directly into migDir (flat layout)
	upPath := path.Join(migDir, migName+".up.sql")
	downPath := path.Join(migDir, migName+".down.sql")

	err := writeMigrationFile(upPath, contentTemplate+upContent, fs)
	if err != nil {
		return nil, fmt.Errorf("on migrate : %w", err)
	}

	err = writeMigrationFile(downPath, contentTemplate+downContent, fs)
	if err != nil {
		return nil, fmt.Errorf("on migrate : %w", err)
	}

	return mig, nil
}

func writeChangelog(migDir string, migrations []*gooseMigration) error {
	lockFile := path.Join(migDir, consts.ChangeLogFileName)

	var buf strings.Builder

	for _, mig := range migrations {
		if mig == nil {
			continue
		}

		done := "-"
		if mig.Done {
			done = "+"
		}

		buf.WriteString(done + " " + mig.Tag + " " + mig.Name + " " + mig.Checksum + "\n")
	}

	return os.WriteFile(lockFile, []byte(buf.String()), filePermissions)
}

func writeMigrationFile(filePath, content string, aferoFs afero.Fs) error {
	fs := &afero.Afero{Fs: aferoFs}

	_, err := fs.Stat(filePath)
	if err == nil {
		return fmt.Errorf("file '%s' already exists", filePath)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat error for file %s: %w", filePath, err)
	}

	err = fs.WriteFile(filePath, []byte(content), filePermissions)
	if err != nil {
		return fmt.Errorf("failed to create file %s: %w", filePath, err)
	}

	return nil
}

func moveGooseMigrationFiles(files map[string]string, migDir string, aferoFs afero.Fs) error {
	fs := &afero.Afero{Fs: aferoFs}

	err := os.MkdirAll(gooserepo.GooseMovedDirName, os.ModePerm)
	if err != nil {
		return fmt.Errorf("failed to create goose migration dir: %w", err)
	}

	for _, file := range files {
		newPath := strings.Replace(file, migDir+"/", gooserepo.GooseMovedDirName+"/", 1)

		err := fs.Rename(file, newPath)
		if err != nil {
			return err
		}
	}

	return nil
}
