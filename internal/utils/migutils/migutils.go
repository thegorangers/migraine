package migutils

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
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
		if !strings.HasSuffix(fileName, ".sql") ||
			strings.HasSuffix(fileName, ".up.sql") ||
			strings.HasSuffix(fileName, ".down.sql") {
			continue
		}

		base := strings.TrimSuffix(fileName, ".sql")

		versionPrefix, name, ok := strings.Cut(base, "_")
		if !ok || name == "" {
			continue
		}

		versionID, parseErr := strconv.ParseInt(versionPrefix, 10, 64)
		if parseErr != nil || versionID <= 0 {
			continue
		}

		// Goose writes zero-padded versions (00001_name.sql) while
		// goose_db_version stores an integer (1). Keying by the canonical
		// integer string lets both sides meet; two files normalizing to the
		// same integer are ambiguous and must fail rather than overwrite.
		key := strconv.FormatInt(versionID, 10)
		if existing, dup := migrationFiles[key]; dup {
			return nil, fmt.Errorf("duplicate goose migration version %s: %s and %s",
				key, path.Base(existing), fileName)
		}

		migrationFiles[key] = path.Join(dirPath, fileName)
	}

	return migrationFiles, nil
}

func ParseGooseMigrationFile(
	params *goose.ParseGooseMigrationFileParams,
) (map[string]goose.ParsedGooseMigration, error) {
	file, err := os.Open(params.FileName)
	if err != nil {
		return nil, fmt.Errorf("couldn't open migration file: %w", err)
	}
	defer file.Close()

	baseName := strings.TrimSuffix(filepath.Base(params.FileName), ".sql")

	_, migName, ok := strings.Cut(baseName, "_")
	if !ok || migName == "" {
		migName = baseName
	}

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
		case goose.GooseStatementBeginMark, goose.GooseStatementEndMark:
			// Statement markers group SQL for goose's splitter; they do not
			// undo a file-wide NO TRANSACTION directive.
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
