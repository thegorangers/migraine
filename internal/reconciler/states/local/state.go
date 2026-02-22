package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/thegorangers/migraine/internal/domains"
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

// GetState reads local_to_changelog migration files and returns changelog
func (p *StateProvider) GetState(_ context.Context) (*domains.Changelog, error) {
	var changelog domains.Changelog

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

		// Extract migration name: strip directory prefix and ".up.sql" suffix
		base := filepath.Base(file)
		name := strings.TrimSuffix(base, ".up.sql")

		changelog.Add(name)

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to walk directory: %w", err)
	}

	return &changelog, nil
}

// isUpMigrationFile checks if file is an .up.sql migration file
func isUpMigrationFile(path string) bool {
	return filepath.Ext(path) == ".sql" &&
		len(path) > 7 &&
		path[len(path)-7:] == ".up.sql"
}
