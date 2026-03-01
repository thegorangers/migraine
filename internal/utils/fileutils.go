package utils

import (
	"fmt"
	"os"
	"path/filepath"
)

// FindFile walks the directory tree to find a file by name.
// Returns the full path to the first matching file or an error if not found.
func FindFile(root, fileName string) (string, error) {
	var found string

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && info.Name() == fileName {
			found = path

			return filepath.SkipAll
		}

		return nil
	})
	if err != nil {
		return "", err
	}

	if found == "" {
		return "", fmt.Errorf("file %s not found in %s", fileName, root)
	}

	return found, nil
}
