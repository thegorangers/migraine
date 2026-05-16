// Package fmt implements the `migraine fmt` use case: backfill h1
// hashes in migrations/changelog.yml from .up.sql / .down.sql files on
// disk. Idempotent — re-running over a clean changelog is a no-op.
package fmt

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/reconciler/states/local"
)

// Result describes the outcome of a Format call. Empty Updated means
// the changelog already matched disk; non-empty Missing means revisions
// referenced in changelog.yml that have no corresponding .up.sql file.
type Result struct {
	Updated []string
	Missing []string
}

// Format reads migrations/changelog.yml + disk SQL files under
// migrationDir, computes h1 hashes, and rewrites changelog.yml in
// place. When checkOnly is true the file is not written; len(Updated)>0
// then signals "out of sync".
func Format(ctx context.Context, migrationDir string, checkOnly bool, logger *slog.Logger) (Result, error) {
	if logger == nil {
		logger = slog.Default()
	}

	changelogPath := filepath.Join(migrationDir, consts.ChangeLogFileName)

	existing, err := (&domains.Changelog{}).ReadFrom(changelogPath)
	if err != nil {
		return Result{}, fmt.Errorf("read changelog: %w", err)
	}
	if existing == nil {
		existing = &domains.Changelog{}
	}

	provider := local.NewStateProvider(local.WithMigrationDir(migrationDir), local.WithLogger(logger))
	fresh, err := provider.GetState(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("read disk state: %w", err)
	}

	freshByName := make(map[string]*domains.Migration, len(fresh.Revisions))
	for _, m := range fresh.Revisions {
		freshByName[m.Name] = m
	}

	var result Result
	for _, rev := range existing.Revisions {
		freshRev, ok := freshByName[rev.Name]
		if !ok {
			result.Missing = append(result.Missing, rev.Name)
			continue
		}

		freshUp := freshRev.Hash.Up
		freshDown := freshRev.Hash.Down

		currentUp := ""
		currentDown := ""
		if rev.Hash != nil {
			currentUp = rev.Hash.Up
			currentDown = rev.Hash.Down
		}

		if currentUp != freshUp || currentDown != freshDown {
			result.Updated = append(result.Updated, rev.Name)
			rev.Hash = &domains.MigrationHash{Up: freshUp, Down: freshDown}
		}
	}

	if !checkOnly && len(result.Updated) > 0 {
		if err := existing.WriteTo(changelogPath); err != nil {
			return result, fmt.Errorf("write changelog: %w", err)
		}
	}

	return result, nil
}
