package migutils

import (
	"fmt"
	"os"
	"path/filepath"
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
