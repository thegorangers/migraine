// Package fmt implements the `migraine fmt` use case: bring changelog.yml
// into agreement with the migration files on disk.
//
// Fmt is an instrument, not a gate. It never refuses to do what it was asked,
// because a deliberate replacement of a migration has to stay possible —
// otherwise there is no way to reach a desired state during an incident. What
// it does instead is report loudly: recomputing the hash of an already
// finalised migration is listed separately from filling in an unknown one, so
// someone who did not realise they were editing an applied migration sees its
// name.
package fmt

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/integrity"
	"github.com/thegorangers/migraine/internal/utils"
)

// Recompute records a hash that changed for a revision already carrying one.
type Recompute struct {
	Name string
	Side integrity.Side
	From string
	To   string
}

// Result describes what Format did, split by meaning rather than by mechanism.
type Result struct {
	// Filled are revisions whose unknown hashes were computed — routine.
	Filled []string
	// Added are .up.sql files that had no changelog entry and got one —
	// a lost merge hunk or a copied file.
	Added []string
	// Recomputed are hashes that already existed and changed — the one
	// outcome that deserves a human's attention.
	Recomputed []Recompute
	// Rehashed are revisions converted from h1 to h2 by WithRehash.
	Rehashed []string
	// Missing are changelog entries with no .up.sql on disk.
	Missing []string
}

// Changed reports whether Format wrote, or would write, the changelog.
func (r Result) Changed() bool {
	return len(r.Filled) > 0 || len(r.Added) > 0 || len(r.Recomputed) > 0 || len(r.Rehashed) > 0
}

type options struct {
	checkOnly bool
	rehash    bool
}

// Option configures Format.
type Option func(*options)

// WithCheckOnly reports what would change without writing the file.
func WithCheckOnly(v bool) Option { return func(o *options) { o.checkOnly = v } }

// WithRehash converts surviving h1 hashes to h2. Kept behind a flag so an
// ordinary fmt does not produce a whole-file diff.
func WithRehash(v bool) Option { return func(o *options) { o.rehash = v } }

// Format reconciles changelog.yml under migrationDir with the SQL files on
// disk and rewrites it in place. It is idempotent.
func Format(_ context.Context, migrationDir string, logger *slog.Logger, opts ...Option) (Result, error) {
	if logger == nil {
		logger = slog.Default()
	}

	var o options
	for _, opt := range opts {
		opt(&o)
	}

	changelogPath := filepath.Join(migrationDir, consts.ChangeLogFileName)

	existing, err := (&domains.Changelog{Version: "", Revisions: nil}).ReadFrom(changelogPath)
	if err != nil {
		return Result{}, fmt.Errorf("read changelog: %w", err)
	}

	if existing == nil {
		existing = &domains.Changelog{Version: "", Revisions: nil}
	}

	onDisk, duplicates, err := integrity.Scan(migrationDir)
	if err != nil {
		return Result{}, err
	}

	// Two files sharing a basename would make "which file does this entry
	// cover?" arbitrary, and fmt would silently record one of them. Report
	// every collision, sorted: iterating a map to pick one would name a
	// different file on each run.
	if len(duplicates) > 0 {
		names := sortedNames(duplicates)

		lines := make([]string, 0, len(names))
		for _, name := range names {
			lines = append(lines, fmt.Sprintf("%q: %s", name, strings.Join(duplicates[name], ", ")))
		}

		return Result{}, fmt.Errorf("duplicate migration name(s): %s", strings.Join(lines, "; "))
	}

	var result Result

	recorded := make(map[string]struct{}, len(existing.Revisions))

	for _, rev := range existing.Revisions {
		if rev == nil {
			continue
		}

		recorded[rev.Name] = struct{}{}

		disk, ok := onDisk[rev.Name]
		if !ok {
			result.Missing = append(result.Missing, rev.Name)

			continue
		}

		err := updateRevision(rev, disk, &o, &result, false)
		if err != nil {
			return Result{}, err
		}
	}

	// Files with no entry are added in disk order, so the result is stable.
	for _, name := range sortedNames(onDisk) {
		if _, ok := recorded[name]; ok {
			continue
		}

		rev := &domains.Migration{Name: name} //nolint:exhaustruct // hashes filled below

		// A brand-new entry is reported as Added, not as Added *and* Filled:
		// its hashes were never unknown, they simply did not exist yet.
		err := updateRevision(rev, onDisk[name], &o, &result, true)
		if err != nil {
			return Result{}, err
		}

		existing.Revisions = append(existing.Revisions, rev)
		result.Added = append(result.Added, name)
	}

	if !o.checkOnly && result.Changed() {
		err := existing.WriteTo(changelogPath)
		if err != nil {
			return result, fmt.Errorf("write changelog: %w", err)
		}

		logger.Debug("changelog rewritten", "path", changelogPath)
	}

	return result, nil
}

// updateRevision brings one revision's hashes in line with its files.
func updateRevision(
	rev *domains.Migration, disk integrity.OnDisk, o *options, result *Result, isNew bool,
) error {
	if rev.Hash == nil {
		rev.Hash = &domains.MigrationHash{} //nolint:exhaustruct // both sides set below
	}

	up, upErr := resolveSide(rev.Name, integrity.SideUp, rev.Hash.Up, disk.UpPath, o, result)
	if upErr != nil {
		return upErr
	}

	down, downErr := resolveSide(rev.Name, integrity.SideDown, rev.Hash.Down, disk.DownPath, o, result)
	if downErr != nil {
		return downErr
	}

	if !isNew && (isFilled(rev.Hash.Up, up) || isFilled(rev.Hash.Down, down)) {
		result.Filled = appendOnce(result.Filled, rev.Name)
	}

	rev.Hash.Up, rev.Hash.Down = up, down

	return nil
}

// resolveSide returns the hash one side of a revision should carry.
func resolveSide(
	name string, side integrity.Side, recorded, path string, o *options, result *Result,
) (string, error) {
	// No file on this side: there is nothing to hash, and an empty string is
	// how "not applicable" has always been spelled here.
	if path == "" {
		return "", nil
	}

	if recorded == "" {
		return utils.CalcH2ByPath(path)
	}

	prefix, err := utils.HashPrefix(recorded)
	if err != nil {
		// An unreadable hash is treated as unknown rather than as a reason to
		// refuse: fmt does not have refusals.
		return utils.CalcH2ByPath(path)
	}

	sameAlgo, err := utils.CalcByPath(prefix, path)
	if err != nil {
		return "", err
	}

	if sameAlgo != recorded {
		fresh, fErr := utils.CalcH2ByPath(path)
		if fErr != nil {
			return "", fErr
		}

		result.Recomputed = append(result.Recomputed, Recompute{
			Name: name, Side: side, From: recorded, To: fresh,
		})

		return fresh, nil
	}

	// The hash still verifies. Converting it to h2 is a separate, opt-in act:
	// doing it here would turn every fmt into a whole-file diff.
	if prefix == utils.H1Prefix && o.rehash {
		fresh, fErr := utils.CalcH2ByPath(path)
		if fErr != nil {
			return "", fErr
		}

		result.Rehashed = appendOnce(result.Rehashed, name)

		return fresh, nil
	}

	return recorded, nil
}

func isFilled(before, after string) bool { return before == "" && after != "" }

func appendOnce(dst []string, v string) []string {
	if slices.Contains(dst, v) {
		return dst
	}

	return append(dst, v)
}

func sortedNames[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}

	slices.Sort(out)

	return out
}
