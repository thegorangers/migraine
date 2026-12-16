package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/utils"
)

// StateProvider provides state from local_to_changelog migration files
type StateProvider struct {
	opts options
}

// NewStateProvider creates provider for local_to_changelog files
func NewStateProvider(opts ...Option) *StateProvider {
	o := defaultOptions()
	for _, opt := range opts {
		opt.apply(&o)
	}

	return &StateProvider{opts: o}
}

// GetState reads local_to_changelog migration files and returns changelog.
// Files are collected from all subdirectories and sorted by name
// (the counter prefix runs across version directories, so name order is
// apply order regardless of layout).
func (p *StateProvider) GetState(_ context.Context) (*domains.Changelog, error) {
	type entry struct {
		name   string
		upPath string
	}

	var entries []entry

	err := filepath.Walk(p.opts.migrationDir, func(file string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		if !isUpMigrationFile(file) {
			return nil
		}

		base := filepath.Base(file)
		name := strings.TrimSuffix(base, ".up.sql")

		entries = append(entries, entry{name: name, upPath: file})

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to walk directory: %w", err)
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })

	var changelog domains.Changelog

	for _, e := range entries {
		upHash, hErr := utils.CalcH2ByPath(e.upPath)
		if hErr != nil {
			return nil, fmt.Errorf("failed to hash %s: %w", e.upPath, hErr)
		}

		downHash := ""

		downPath := strings.TrimSuffix(e.upPath, ".up.sql") + ".down.sql"

		_, downStatErr := os.Stat(downPath)
		if downStatErr == nil {
			dh, dhErr := utils.CalcH2ByPath(downPath)
			if dhErr != nil {
				return nil, fmt.Errorf("failed to hash %s: %w", downPath, dhErr)
			}

			downHash = dh
		}

		//nolint:exhaustruct // Transactional defaults to nil
		changelog.Revisions = append(changelog.Revisions, &domains.Migration{
			Name: e.name,
			Hash: &domains.MigrationHash{Up: upHash, Down: downHash},
		})
	}

	return &changelog, nil
}

// isUpMigrationFile checks if file is an .up.sql migration file
func isUpMigrationFile(path string) bool {
	return filepath.Ext(path) == ".sql" &&
		len(path) > 7 &&
		path[len(path)-7:] == ".up.sql"
}
