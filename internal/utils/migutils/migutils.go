package migutils

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/thegorangers/migraine/internal/repositories/goose"
)

func DirectoryMigrationsList(dirPath, direction string) ([]string, error) {
	var matchedFiles []string

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, fmt.Errorf("error reading directory %s: %w", dirPath, err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()

		matched, err := filepath.Match("*."+direction+".sql", name)
		if err != nil {
			return nil, fmt.Errorf("error matching filename: %w", err)
		}

		if matched {
			matchedFiles = append(matchedFiles, name)
		}
	}

	return matchedFiles, nil
}

func GetGooseMigrationFilesMap(dirPath string) (map[string]string, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, err
	}

	migrationFiles := make(map[string]string, len(entries))

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		fileName := entry.Name()

		fileNameParts := strings.Split(fileName, "_")
		if len(fileNameParts) == 0 {
			continue
		}

		revisionVersionID := fileNameParts[0]

		migrationFiles[revisionVersionID] = path.Join(dirPath, fileName)
	}

	return migrationFiles, err
}

func ParseGooseMigrationFile(
	params *goose.ParseGooseMigrationFileParams,
) (map[string]goose.ParsedGooseMigration, error) {
	file, err := os.Open(params.FileName)
	if err != nil {
		return nil, fmt.Errorf("couldn't open migration file: %w", err)
	}
	defer file.Close()

	migName := strings.TrimPrefix(params.FileName, params.MigDir+"/"+params.RevisionVersionID+"_")
	migName = strings.TrimSuffix(migName, ".sql")

	scanner := bufio.NewScanner(file)

	insideUp := false
	insideDown := false
	isNoTransaction := false

	migrationUpContent := ""
	migrationDownContent := ""

	var (
		migrationDownContentSb89 strings.Builder
		migrationUpContentSb89   strings.Builder
	)

	for scanner.Scan() {
		line := scanner.Text()

		switch line {
		case "":
			continue
		case goose.GooseUpMark:
			insideDown = false
			insideUp = true

			continue
		case goose.GooseDownMark:
			insideUp = false
			insideDown = true

			continue
		case goose.GooseNoTransactionMark:
			isNoTransaction = true

			continue
		case goose.GooseStatementBeginMark:
			isNoTransaction = false

			continue
		case goose.GooseStatementEndMark:
			isNoTransaction = false

			continue
		}

		if insideUp {
			migrationUpContentSb89.WriteString(line + "\n")
		}

		if insideDown {
			migrationDownContentSb89.WriteString(line + "\n")
		}
	}

	migrationDownContent += migrationDownContentSb89.String()
	migrationUpContent += migrationUpContentSb89.String()

	scanErr := scanner.Err()
	if scanErr != nil {
		return nil, fmt.Errorf("error reading migration file: %w", scanErr)
	}

	return map[string]goose.ParsedGooseMigration{
		"UP": {
			IsTx:    !isNoTransaction,
			Content: migrationUpContent,
			Done:    params.Done,
			Name:    migName,
		},
		"DOWN": {
			IsTx:    !isNoTransaction,
			Content: migrationDownContent,
			Done:    params.Done,
			Name:    migName,
		},
	}, nil
}
