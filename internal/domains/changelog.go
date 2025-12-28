package domains

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/thegorangers/migraine/internal/utils"
)

type Changelog struct {
	Revisions Revisions `yaml:"revisions"`
}

func (c *Changelog) GetCurrentVersion() string {
	if c == nil || len(c.Revisions) == 0 {
		return ""
	}

	for i := len(c.Revisions) - 1; i >= 0; i-- {
		if c.Revisions[i] != nil {
			return c.Revisions[i].Tag
		}
	}

	return ""
}

func (c *Changelog) FindVersionIndex(version string) int {
	if c == nil || len(c.Revisions) == 0 {
		return -1
	}

	for i, rev := range c.Revisions {
		if rev != nil && rev.Tag == version {
			return i
		}
	}

	return -1
}

func (c *Changelog) FilterUpToIndex(targetIndex int) *Changelog {
	filtered := &Changelog{Revisions: make([]*Revision, 0)}

	if c == nil || targetIndex < 0 {
		return filtered
	}

	maxIndex := targetIndex + 1
	if maxIndex > len(c.Revisions) {
		maxIndex = len(c.Revisions)
	}

	filtered.Revisions = append(filtered.Revisions, c.Revisions[:maxIndex]...)

	return filtered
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

func (c *Changelog) Difference(ctx context.Context, second *Changelog) *Changelog {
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
			if revision := second.Revisions[i].Difference(ctx, v); revision != nil {
				result.Revisions = append(result.Revisions, revision)
			}
		} else {
			result.Revisions = append(result.Revisions, second.Revisions[i])
		}
	}

	return &result
}

func (c *Changelog) ReadFrom(path string) (*Changelog, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil
		}

		return nil, err
	}
	defer func(f *os.File) { _ = f.Close() }(file)

	if _err := yaml.NewDecoder(file).Decode(c); _err != nil {
		return nil, fmt.Errorf("failed to decode changelog: %w", _err)
	}

	return c, nil
}

func (c *Changelog) WriteTo(path string) error {
	const yamlIndent = 2

	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("failed to create changelog file: %w", err)
	}
	defer func(f *os.File) { _ = f.Close() }(file)

	encoder := yaml.NewEncoder(file)
	encoder.SetIndent(yamlIndent)

	if _err := encoder.Encode(c); _err != nil {
		return fmt.Errorf("failed to encode changelog: %w", _err)
	}

	return nil
}
