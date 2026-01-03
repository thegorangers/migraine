package diff

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/thegorangers/migraine/internal/reconciler"
	"github.com/thegorangers/migraine/internal/reconciler/states/changelog"
	"github.com/thegorangers/migraine/internal/reconciler/states/database"
	"github.com/thegorangers/migraine/internal/reconciler/states/local"
	"github.com/thegorangers/migraine/internal/repositories/migraine"
)

// Result contains the results of comparing migration states.
type Result struct {
	LocalVsChangelog *reconciler.DiffResult
	ChangelogVsDB    *reconciler.DiffResult
	HasDatabase      bool
	DatabaseError    error
}

// Diff handles comparison of migration states across local_to_changelog files, changelog, and changelogtodb.
type Diff struct {
	repo *migraine.Repo
	opts options
}

// New creates a new diff use case.
func New(repo *migraine.Repo, opts ...Option) *Diff {
	o := defaultOptions()
	for _, opt := range opts {
		opt.apply(&o)
	}

	return &Diff{
		repo: repo,
		opts: o,
	}
}

// Execute performs the comparison and returns the results.
func (uc *Diff) Execute(ctx context.Context) error {
	//nolint:exhaustruct
	result := &Result{
		HasDatabase: uc.repo != nil,
	}

	localProvider := local.NewStateProvider(
		local.WithMigrationDir(uc.opts.migrationDir),
		local.WithLogger(uc.opts.logger),
	)
	changelogProvider := changelog.NewStateProvider(
		changelog.WithMigrationDir(uc.opts.migrationDir),
		changelog.WithChangelogFile(uc.opts.changelogFile),
		changelog.WithLogger(uc.opts.logger),
	)

	localState, err := localProvider.GetState(ctx)
	if err != nil {
		return err
	}

	changelogState, err := changelogProvider.GetState(ctx)
	if err != nil {
		return err
	}

	result.LocalVsChangelog = reconciler.ComputeDiff(localState, changelogState)

	if uc.repo != nil {
		dbProvider := database.NewStateProvider(
			uc.repo,
			uc.opts.migrationDir,
			uc.opts.logger,
			database.WithLogger(uc.opts.logger),
		)

		if dbState, _err := dbProvider.GetState(ctx); _err != nil {
			result.DatabaseError = _err
		} else {
			result.ChangelogVsDB = reconciler.ComputeDiff(changelogState, dbState)
		}
	}

	printResults(os.Stdout, result, true)

	return nil
}

func printResults(w io.Writer, result *Result, verbose bool) {
	// Print header
	writeString(w, "\n")
	writeString(w, "Migration Diff\n")
	writeString(w, "==============\n")
	writeString(w, "\n")

	// Print local_to_changelog vs changelog
	printDiffSection(w, "Local Files vs Changelog", result.LocalVsChangelog, verbose)

	// Print changelog vs changelog_to_db if available
	if result.HasDatabase {
		if result.DatabaseError != nil {
			writeFormat(w, "Database: Failed to read state (%v)\n", result.DatabaseError)
			writeString(w, "\n")
		} else if result.ChangelogVsDB != nil {
			printDiffSection(w, "Changelog vs Database", result.ChangelogVsDB, verbose)
		}
	} else {
		writeString(w, "Database: Not configured (no DSN)\n")
		writeString(w, "\n")
	}

	// Print summary
	printSummary(w, result.LocalVsChangelog)
}

func printDiffSection(w io.Writer, title string, diff *reconciler.DiffResult, verbose bool) {
	writeFormat(w, "%s:\n", title)
	writeString(w, strings.Repeat("-", len(title)+1)+"\n")

	if !diff.HasChanges() {
		writeString(w, "  In sync\n")
		writeString(w, "\n")

		return
	}

	const tabPadding = 2

	tw := tabwriter.NewWriter(w, 0, 0, tabPadding, ' ', 0)

	if len(diff.Added) > 0 {
		writeFormat(tw, "  Added (%d):\n", len(diff.Added))

		for _, entry := range diff.Added {
			writeFormat(tw, "    [+] %s/%s\n", entry.Tag, entry.Migration.Name)

			if verbose && entry.Migration.Hash != nil {
				writeFormat(tw, "        Hash: %s\n", entry.Migration.Hash.Up)
			}
		}
	}

	if len(diff.Modified) > 0 {
		writeFormat(tw, "  Modified (%d):\n", len(diff.Modified))

		for _, entry := range diff.Modified {
			writeFormat(tw, "    [~] %s/%s\n", entry.Tag, entry.Migration.Name)

			if verbose {
				if entry.OldHash != nil {
					writeFormat(tw, "        Old: %s\n", entry.OldHash.Up)
				}

				if entry.NewHash != nil {
					writeFormat(tw, "        New: %s\n", entry.NewHash.Up)
				}
			}
		}
	}

	if len(diff.Removed) > 0 {
		writeFormat(tw, "  Removed (%d):\n", len(diff.Removed))

		for _, entry := range diff.Removed {
			writeFormat(tw, "    [-] %s/%s\n", entry.Tag, entry.Migration.Name)
		}
	}

	tw.Flush()
	writeString(w, "\n")
}

func printSummary(w io.Writer, localVsChangelog *reconciler.DiffResult) {
	writeString(w, "Summary\n")
	writeString(w, "-------\n")

	if !localVsChangelog.HasChanges() {
		writeString(w, "  All states are in sync!\n")
		writeString(w, "\n")
		writeString(w, "Run 'migraine apply' to apply any pending changelog_to_db migrations.\n")
	} else {
		total := len(localVsChangelog.Added) + len(localVsChangelog.Modified) + len(localVsChangelog.Removed)
		writeFormat(w, "  %d change(s) detected\n", total)
		writeString(w, "\n")
		writeString(w, "Run 'migraine apply' to synchronize all states.\n")
	}

	writeString(w, "\n")
}

func writeString(w io.Writer, s string) {
	_, _ = io.WriteString(w, s)
}

func writeFormat(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}
