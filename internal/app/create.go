package app

import (
	"fmt"
	"github.com/spf13/afero"
	"log"
	"os"
	"path/filepath"
)

//
//type Creator interface {
//	Create() error
//}
//
//type Flags struct {
//	Mode      string
//	Dir       string
//	ChangeSet string
//	Name      string
//}
//
//type FPlain struct {
//	Flag Flags
//}
//
//type FChangeSet struct {
//	Flag Flags
//}

type Creator struct {
	Mode      string
	Dir       string
	ChangeSet string
	Name      string
}

func (c *Creator) Create() error {
	fs := afero.NewOsFs()

	var basePath string
	switch c.Mode {
	case "plain":
		basePath = c.Dir
	case "change-set":
		basePath = filepath.Join(c.Dir, c.ChangeSet)
	default:
		return fmt.Errorf("unknown mode: %s", c.Mode)
	}

	err := fs.MkdirAll(basePath, os.ModePerm)
	if err != nil {
		log.Fatalf("failed to create dir: %v", err)
	}

	var upFile, downFile string
	switch c.Mode {
	case "plain":
		upFile = filepath.Join(basePath, fmt.Sprintf("%s.up.sql", c.Name))
		downFile = filepath.Join(basePath, fmt.Sprintf("%s.down.sql", c.Name))
	case "change-set":
		upFile = filepath.Join(basePath, fmt.Sprintf("%s_%s.up.sql", c.ChangeSet, c.Name))
		downFile = filepath.Join(basePath, fmt.Sprintf("%s_%s.down.sql", c.ChangeSet, c.Name))
	}

	return createMigrationFile([]string{upFile, downFile})
}

func createMigrationFile(files []string) error {
	fs := afero.NewOsFs()
	for _, path := range files {
		_, err := fs.Stat(path)
		if err == nil {
			return fmt.Errorf("file already exists: %w", err)
		}

		if !os.IsNotExist(err) {
			return fmt.Errorf("stat error for file %s: %w", path, err)
		}

		err = afero.WriteFile(fs, path, []byte("-- +migrane\n-- SQL in section is executed when this migration is applied.\n"), 0644)
		if err != nil {
			return fmt.Errorf("failed to create file %s: %w", path, err)
		}
	}

	return nil

}
