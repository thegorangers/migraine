package migutils

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/thegorangers/migraine/internal/datastruct"
)

func DirectoryMigrationsList(dirPath, direction string) ([]string, error) {
	var matchedFiles []string

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil, fmt.Errorf("error reading directory %s: %v", dirPath, err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		matched, err := filepath.Match("*."+direction+".sql", name)
		if err != nil {
			return nil, fmt.Errorf("error matching filename: %v", err)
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

func ParseGooseMigrationFile(params *datastruct.ParseGooseMigrationFileParams) (map[string]datastruct.ParsedGooseMigration, error) {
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

	migrationUpContent := datastruct.EmptyString
	migrationDownContent := datastruct.EmptyString

	for scanner.Scan() {
		line := scanner.Text()

		switch line {
		case datastruct.EmptyString:
			continue
		case datastruct.GooseUpMark:
			insideDown = false
			insideUp = true
			continue
		case datastruct.GooseDownMark:
			insideUp = false
			insideDown = true
			continue
		case datastruct.GooseNoTransactionMark:
			isNoTransaction = true
			continue
		case datastruct.GooseStatementBeginMark:
			isNoTransaction = false
			continue
		case datastruct.GooseStatementEndMark:
			isNoTransaction = false
			continue
		}

		if insideUp {
			migrationUpContent += line + "\n"
		}
		if insideDown {
			migrationDownContent += line + "\n"
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading migration file: %w", err)
	}

	return map[string]datastruct.ParsedGooseMigration{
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
