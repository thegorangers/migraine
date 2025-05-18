package migutils

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/thegorangers/migraine/internal/datastruct"
	"github.com/thegorangers/migraine/internal/utils"
)

func GetMigrations(dir, mode string) (datastruct.MigraineRevisions, error) {
	files, err := getMigrationsFiles(dir)
	if err != nil {
		return nil, err
	}

	var revs datastruct.MigraineRevisions
	revsMap := make(map[string]map[string][]byte)
	changeSetsOrder := make([]string, 0)
	migrationsOrder := make(map[string][]string)

	for _, file := range files {
		parts := strings.Split(file, "/")
		if len(parts) != 3 {
			return nil, errors.New(fmt.Sprintf("bad file path format: %q", file))
		}

		if !strings.HasSuffix(parts[2], fmt.Sprintf(".%s.sql", mode)) {
			continue
		}

		if !slices.Contains(changeSetsOrder, parts[1]) {
			changeSetsOrder = append(changeSetsOrder, parts[1])
		}

		migrationsOrder[parts[1]] = append(migrationsOrder[parts[1]], parts[2])

		fc, err := getFileContents(file)
		if err != nil {
			return nil, err
		}

		if _, ok := revsMap[parts[1]]; ok {
			revsMap[parts[1]][parts[2]] = fc
		} else {
			revsMap[parts[1]] = map[string][]byte{
				parts[2]: fc,
			}
		}
	}

	for _, tag := range changeSetsOrder {
		cs := &datastruct.ChangeSet{
			Tag:        tag,
			Migrations: make([]*datastruct.Migration, 0, len(revsMap[tag])),
		}
		for _, mig := range migrationsOrder[tag] {
			cs.Migrations = append(cs.Migrations, &datastruct.Migration{
				Tag:      tag,
				Name:     mig,
				Content:  revsMap[tag][mig],
				Checksum: utils.CalcH1(revsMap[tag][mig]),
			})
		}

		revs = append(revs, cs)
	}

	return revs, nil
}

func getMigrationsFiles(dir string) ([]string, error) {
	var files []string

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Strings(files)
	return files, nil
}

func getFileContents(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return data, nil
}
