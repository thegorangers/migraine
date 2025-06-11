package migutils

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/thegorangers/migraine/internal/datastruct"
)

func GetMigrations(migrationsDirectory, direction, mode string) (datastruct.MigraineRevisions, error) {
	var revs datastruct.MigraineRevisions

	migrationsChangeLogFile, err := os.Open(path.Join(migrationsDirectory, datastruct.ChangeLogFileName))
	if err != nil {
		return nil, fmt.Errorf("cannot open file: %w", err)
	}
	defer migrationsChangeLogFile.Close()

	migrationsChangeLogFileScanner := bufio.NewScanner(migrationsChangeLogFile)
	for migrationsChangeLogFileScanner.Scan() {
		line := migrationsChangeLogFileScanner.Text()
		if line != datastruct.EmptyString {
			parts := strings.Fields(line)
			if len(parts) > 0 {
				changeSetName := parts[len(parts)-1]

				cs := &datastruct.ChangeSet{
					Tag:        changeSetName,
					Migrations: make([]*datastruct.Migration, 0, 1),
				}

				if mode == datastruct.ModeChangeSet {
					changeSetLogFile, err := os.Open(path.Join(migrationsDirectory, changeSetName, datastruct.ChangeLogFileName))
					if err != nil {
						return nil, fmt.Errorf("cannot open file: %w", err)
					}

					changeSetLogFileScanner := bufio.NewScanner(changeSetLogFile)
					for changeSetLogFileScanner.Scan() {
						migrationLine := changeSetLogFileScanner.Text()
						if migrationLine != datastruct.EmptyString {
							migParts := strings.Fields(migrationLine)
							migrationName := fmt.Sprintf("%s.%s.sql", migParts[len(parts)-1], direction)

							cs.Migrations = append(cs.Migrations, &datastruct.Migration{
								Tag:  changeSetName,
								Name: migrationName,
							})
						}
					}

					err = changeSetLogFile.Close()
					if err != nil {
						return nil, err
					}
				} else {
					migrationName := fmt.Sprintf("%s.%s.sql", changeSetName, direction)

					cs.Migrations = append(cs.Migrations, &datastruct.Migration{
						Tag:  changeSetName,
						Name: migrationName,
					})
				}

				if len(cs.Migrations) > 0 {
					revs = append(revs, cs)
				}
			}
		}
	}

	return revs, nil
}
