package lock

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/thegorangers/migraine/internal/datastruct"
)

func ParseLockFilePlain() (datastruct.MigraineRevisions, error) {
	file, err := os.Open(datastruct.LockFile)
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
			Tag: parts[0],
			Migrations: []*datastruct.Migration{
				{
					Tag:      parts[0],
					Name:     parts[1],
					Checksum: parts[2],
				},
			},
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading lockfile: %w", err)
	}

	return revs, nil
}

func ParseLockFileChangeSets() (datastruct.MigraineRevisions, error) {
	file, err := os.Open(datastruct.LockFile)
	if err != nil {
		return nil, fmt.Errorf("couldn't open lockfile: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)

	var changeSets []*datastruct.ChangeSet

	var currentMigrations []*datastruct.Migration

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
				Migrations: currentMigrations,
			})
			inChangeSet = false
		default:
			if inChangeSet {
				parts := strings.Fields(line)
				if len(parts) != 3 {
					return nil, fmt.Errorf("wrong line format: %s", line)
				}

				migration := &datastruct.Migration{
					Tag:      parts[0],
					Name:     parts[1],
					Checksum: parts[2],
				}
				currentMigrations = append(currentMigrations, migration)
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
