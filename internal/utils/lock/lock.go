package lock

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/spf13/afero"

	"github.com/thegorangers/migraine/internal/datastruct"
)

func ParseLockFilePlain(migDir string) (datastruct.MigraineRevisions, error) {
	file, err := os.Open(path.Join(migDir, datastruct.ChangeLogFileName))
	if err != nil {
		return nil, fmt.Errorf("couldn't open lockfile: %w", err)
	}
	defer file.Close()

	var revs datastruct.MigraineRevisions

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		parts := strings.Fields(line)

		revs = append(revs, &datastruct.ChangeSet{
			Done: parts[0] == "+",
			Tag:  parts[1],
			Migrations: []*datastruct.Migration{
				{
					Tag:      parts[1],
					Name:     parts[2],
					Checksum: parts[3],
				},
			},
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading lockfile: %w", err)
	}

	return revs, nil
}

func ParseLockFileChangeSets(migDir string) (datastruct.MigraineRevisions, error) {
	file, err := os.Open(path.Join(migDir, datastruct.ChangeLogFileName))
	if err != nil {
		return nil, fmt.Errorf("couldn't open lockfile: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)

	var changeSets []*datastruct.ChangeSet

	var currentMigrations []*datastruct.Migration

	var currentChangeSetCheckSum string

	var currentChangeSetDone bool

	inChangeSet := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		switch line {
		case datastruct.ChangeSetStart:
			if inChangeSet {
				return nil, datastruct.ErrEmbeddedChangeSet
			}

			inChangeSet = true
			currentMigrations = nil
		case datastruct.ChangeSetEnd:
			if !inChangeSet {
				return nil, datastruct.ErrUnexpectedChangeSetEnd
			}

			if len(currentMigrations) == 0 {
				return nil, datastruct.ErrEmptyChangeSet
			}

			changeSets = append(changeSets, &datastruct.ChangeSet{
				Tag:        currentMigrations[0].Tag,
				Checksum:   currentChangeSetCheckSum,
				Done:       currentChangeSetDone,
				Migrations: currentMigrations,
			})
			inChangeSet = false
			currentChangeSetDone = false
		default:
			if inChangeSet {
				parts := strings.Fields(line)

				switch len(parts) {
				case 1:
					if parts[0] == "+" {
						currentChangeSetDone = true
					}
				case 2:
					currentChangeSetCheckSum = parts[1]
				case 3:
					migration := &datastruct.Migration{
						Tag:      parts[0],
						Name:     parts[1],
						Checksum: parts[2],
					}
					currentMigrations = append(currentMigrations, migration)
				default:
					return nil, fmt.Errorf("wrong line format: %s", line)
				}
			}
		}
	}

	if err := scanner.Err(); err != nil && err != io.EOF {
		return nil, err
	}

	if inChangeSet {
		return nil, datastruct.ErrChangeSetNotClosed
	}

	return changeSets, nil
}

func SaveLockFileRevisions(mode datastruct.Mode, lockFileRevisions datastruct.MigraineRevisions, migDir string) {
	var fileSaved bool
	for !fileSaved {
		switch mode {
		case datastruct.ModePlain:
			if err := lockFileRevisions.SavePlain(migDir); err != nil {
				slog.Error("error saving plain lock", slog.Any("err", err))
				continue
			}
			fileSaved = true
		case datastruct.ModeChangeSet:
			if err := lockFileRevisions.SaveChangeSets(migDir); err != nil {
				slog.Error("error saving change-set lock", slog.Any("err", err))
				continue
			}
			fileSaved = true
		}
	}
}

func WriteChangeLog(revisions datastruct.MigraineRevisions, params datastruct.WriteChangeLogParams) error {
	fs := &afero.Afero{Fs: params.Fs}

	if params.OnCreate {
		SaveLockFileRevisions(params.Mode, revisions, params.Dir)
	}

	if params.Mode == datastruct.ModeChangeSet {
		changeLogEntry := fmt.Sprintf("%s\n\n", params.Name)

		f, err := fs.OpenFile(filepath.Join(params.Dir, params.Changeset, datastruct.ChangeLogFileName), os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o644)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()

		if noDoubles(f, params.Name) {
			if _, err = f.WriteString(changeLogEntry); err != nil {
				return fmt.Errorf("on writeChangeLog failed to write changelog: %w", err)
			}
		}
	}

	return nil
}

func noDoubles(f afero.File, needle string) bool {
	scanner := bufio.NewScanner(f)

	for scanner.Scan() {
		line := scanner.Text()

		lineParts := strings.Split(line, " ")
		if strings.EqualFold(needle, lineParts[len(lineParts)-1]) {
			return false
		}
	}

	return true
}

func CreateDir(path string) error {
	fs := afero.NewOsFs()
	if err := fs.MkdirAll(path, os.ModePerm); err != nil {
		return fmt.Errorf("on lock.CreateDir failed to create dir: %w", err)
	}

	return nil
}
