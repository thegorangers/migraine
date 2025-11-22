package domains

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/thegorangers/migraine/internal/utils"
)

type Changelog struct {
	Revisions Revisions `yaml:"revisions"`
}

func (c *Changelog) Add(dir, filePath string) error {
	if c == nil {
		return nil
	}

	const (
		pathPartsCount = 2
		filePartsCount = 3
	)

	paths := strings.Split(filePath, string(filepath.Separator))
	if len(paths) != pathPartsCount {
		return fmt.Errorf("invalid file path %s", filePath)
	}

	changeSet, filePath := paths[0], paths[1]

	parts := strings.Split(filePath, ".")

	if len(parts) != filePartsCount {
		return fmt.Errorf("invalid file name %s", filePath)
	}

	fileName, _, fileExt := parts[0], parts[1], parts[2]

	upFilePath := strings.Join([]string{dir, changeSet, filePath}, string(filepath.Separator))

	downFileName := fmt.Sprintf("%s.%s.%s", fileName, "down", fileExt)
	downFilePath := strings.Join([]string{dir, changeSet, downFileName}, string(filepath.Separator))

	upHash, err := utils.CalcH1ByPath(upFilePath)
	if err != nil {
		return err
	}

	downHash, err := utils.CalcH1ByPath(downFilePath)
	if err != nil {
		return err
	}

	c.Revisions = c.Revisions.Add(changeSet, &Migration{
		Type: MigrationType(fileExt),
		Name: fileName,
		Hash: &MigrationHash{
			Up:   upHash,
			Down: downHash,
		},
	})

	return nil
}

func (c *Changelog) Difference(second *Changelog) *Changelog {
	switch {
	case c == nil:
		return second
	case second == nil:
		return c
	}

	var (
		result Changelog
		seen   = map[string]*Revision{}
	)

	for i := range c.Revisions {
		seen[c.Revisions[i].Tag] = c.Revisions[i]
	}

	for i := range second.Revisions {
		if v, ok := seen[second.Revisions[i].Tag]; ok {
			if revision := second.Revisions[i].Difference(v); revision != nil {
				result.Revisions = append(result.Revisions, revision)
			}
		} else {
			result.Revisions = append(result.Revisions, second.Revisions[i])
		}
	}

	return &result
}
