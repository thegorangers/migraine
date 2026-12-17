package goose

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"strconv"

	"github.com/spf13/afero"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/domains"
	gooserepo "github.com/thegorangers/migraine/internal/repositories/goose"
	"github.com/thegorangers/migraine/internal/utils"
	"github.com/thegorangers/migraine/internal/utils/migutils"
)

const (
	filePermissions    = 0o644
	dirPermissions     = 0o755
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
	Revision *domains.Migration
	Tag      string
	DownSQL  string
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

	changelog := &domains.Changelog{
		Version:   "",
		Revisions: make([]*domains.Migration, 0, len(migrations)),
	}

	for _, mig := range migrations {
		changelog.Revisions = append(changelog.Revisions, mig.Revision)
	}

	err = changelog.WriteTo(path.Join(migDir, consts.ChangeLogFileName))
	if err != nil {
		return fmt.Errorf("on migrate : on writeChangelog : %w", err)
	}

	for _, mig := range migrations {
		if !mig.Done {
			continue
		}

		err := migraineRepo.RecordMigration(ctx, mig.Tag, mig.Revision.Name, mig.Revision.Hash.Up, mig.DownSQL)
		if err != nil {
			return fmt.Errorf("on migrate : on RecordMigration : %w", err)
		}
	}

	// Move original goose files only after all outputs and records succeeded.
	err = moveGooseMigrationFiles(gooseMigrationFiles, migDir, fs)
	if err != nil {
		return fmt.Errorf("on migrate : on moveGooseMigrationFiles : %w", err)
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

	// Preserve an explicit goose NO TRANSACTION directive in the changelog;
	// otherwise leave Transactional nil so SQL detection applies.
	var txConfig *domains.TxConfig
	if !parsedGooseMigration[gooserepo.GooseUP].IsTx {
		txConfig = &domains.TxConfig{Up: false, Down: false}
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

	upHash, err := utils.CalcH2ByPath(upPath)
	if err != nil {
		return nil, fmt.Errorf("on migrate : on hash up file : %w", err)
	}

	downHash, err := utils.CalcH2ByPath(downPath)
	if err != nil {
		return nil, fmt.Errorf("on migrate : on hash down file : %w", err)
	}

	return &gooseMigration{
		Revision: &domains.Migration{
			Name:          migName,
			Transactional: txConfig,
			Hash:          &domains.MigrationHash{Up: upHash, Down: downHash},
		},
		Tag:     tag,
		DownSQL: contentTemplate + downContent,
		Done:    parsedGooseMigration[gooserepo.GooseUP].Done,
	}, nil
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

	targetDir := path.Join(migDir, gooserepo.GooseMovedDirName)

	err := fs.MkdirAll(targetDir, dirPermissions)
	if err != nil {
		return fmt.Errorf("failed to create goose migration dir: %w", err)
	}

	for _, file := range files {
		newPath := path.Join(targetDir, path.Base(file))

		err := fs.Rename(file, newPath)
		if err != nil {
			return err
		}
	}

	return nil
}
