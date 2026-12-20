// Package integrity checks a migration directory against its changelog.yml
// without touching a database.
//
// It answers one question that matters and several that keep the first one
// answerable: has a file been changed without its hash being recomputed?
// That state is always a mistake, because a deliberate replacement recomputes
// the hash. Everything a deliberate replacement can do — including erasing a
// hash to make a revision look new — is out of scope by design: the hash and
// the file it covers live in the same commit, authored by the same person, so
// this catches carelessness, not intent.
package integrity

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/thegorangers/migraine/internal/domains"
	"github.com/thegorangers/migraine/internal/sqltext"
	"github.com/thegorangers/migraine/internal/utils"
)

// Kind classifies a finding. Callers decide severity: lint fails on some of
// these and merely reports others, per the integrity.* config.
type Kind string

const (
	// KindHashMismatch is the gate: the file changed, the hash did not.
	KindHashMismatch Kind = "hash_mismatch"
	// KindUnknownHash marks a side with no recorded hash yet.
	KindUnknownHash Kind = "unknown_hash"
	// KindMissingFile marks a changelog entry whose .up.sql is gone.
	KindMissingFile Kind = "missing_file"
	// KindOrphanFile marks an .up.sql with no changelog entry — a lost merge
	// hunk or a copied file.
	KindOrphanFile Kind = "orphan_file"
	// KindDuplicateName marks one basename claimed by two files in different
	// version directories, which would make every other check compare against
	// an arbitrary one of them.
	KindDuplicateName Kind = "duplicate_name"
	// KindLegacyHash marks a hash still recorded with the h1 algorithm. It
	// verifies, but with h1's known weaknesses.
	KindLegacyHash Kind = "legacy_hash"
	// KindUnsafeRollbackReplay marks a down migration that cannot run inside a
	// transaction and is not safe to run twice. Such a rollback cannot commit
	// together with its bookkeeping, so replay is the only recovery there is.
	KindUnsafeRollbackReplay Kind = "unsafe_rollback_replay"
)

// Side names which file of a revision a finding is about.
type Side string

const (
	SideUp   Side = "up"
	SideDown Side = "down"
)

// Finding is one problem found in the migration directory.
type Finding struct {
	Kind Kind
	Name string
	Side Side
	// Paths carries the files involved; for KindDuplicateName it holds both.
	Paths []string
	// Recorded and Actual are set for KindHashMismatch.
	Recorded string
	Actual   string
}

// Report is the outcome of one inspection.
type Report struct {
	Findings []Finding
}

// Has reports whether any finding of kind k was produced.
func (r *Report) Has(k Kind) bool {
	for i := range r.Findings {
		if r.Findings[i].Kind == k {
			return true
		}
	}

	return false
}

// Names returns the revision names carrying a finding of kind k, in order and
// without repeats.
func (r *Report) Names(k Kind) []string {
	var (
		out  []string
		seen = map[string]struct{}{}
	)

	for i := range r.Findings {
		f := r.Findings[i]
		if f.Kind != k {
			continue
		}

		if _, dup := seen[f.Name]; dup {
			continue
		}

		seen[f.Name] = struct{}{}
		out = append(out, f.Name)
	}

	return out
}

// OnDisk is one migration found in the directory.
type OnDisk struct {
	Name     string
	UpPath   string
	DownPath string // empty when no .down.sql exists
}

// Scan walks migrationDir and returns the migrations found, keyed by name.
//
// Unlike the local state provider it keys by name *and* reports collisions
// instead of silently keeping the last file seen: catalog restarts numbering
// in every version directory, so a basename is not unique on its own.
func Scan(migrationDir string) (map[string]OnDisk, map[string][]string, error) {
	found := make(map[string]OnDisk)
	seen := make(map[string][]string)

	// A directory that is not there is a broken invocation, not an empty and
	// therefore clean one. Reporting "agrees with the files on disk" for a
	// path that does not exist is how a typo in CI passes as a green check.
	_, statErr := os.Stat(migrationDir)
	if statErr != nil {
		return nil, nil, fmt.Errorf("migration directory %s: %w", migrationDir, statErr)
	}

	walkErr := filepath.Walk(migrationDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() || !strings.HasSuffix(path, ".up.sql") {
			return nil
		}

		name := strings.TrimSuffix(filepath.Base(path), ".up.sql")
		seen[name] = append(seen[name], path)

		downPath := strings.TrimSuffix(path, ".up.sql") + ".down.sql"

		_, downStatErr := os.Stat(downPath)
		if downStatErr != nil {
			downPath = ""
		}

		found[name] = OnDisk{Name: name, UpPath: path, DownPath: downPath}

		return nil
	})
	if walkErr != nil {
		return nil, nil, fmt.Errorf("walk %s: %w", migrationDir, walkErr)
	}

	duplicates := make(map[string][]string)

	for name, paths := range seen {
		if len(paths) > 1 {
			sort.Strings(paths)
			duplicates[name] = paths
		}
	}

	return found, duplicates, nil
}

// Inspect compares changelogPath against the migration files in migrationDir.
//
// It never reads a database, so it behaves identically on a laptop, in CI and
// inside the operator's pod.
func Inspect(migrationDir, changelogPath string) (*Report, error) {
	onDisk, duplicates, err := Scan(migrationDir)
	if err != nil {
		return nil, err
	}

	changelog, err := (&domains.Changelog{Version: "", Revisions: nil}).ReadFrom(changelogPath)
	if err != nil {
		return nil, err
	}

	rep := &Report{Findings: nil}

	for _, name := range sortedKeys(duplicates) {
		rep.Findings = append(rep.Findings, Finding{
			Kind:     KindDuplicateName,
			Name:     name,
			Side:     "",
			Paths:    duplicates[name],
			Recorded: "",
			Actual:   "",
		})
	}

	recorded := make(map[string]struct{}, len(changelog.Revisions))
	duplicateReported := make(map[string]struct{})

	for _, rev := range changelog.Revisions {
		if rev == nil {
			continue
		}

		if _, exists := recorded[rev.Name]; exists {
			if _, reported := duplicateReported[rev.Name]; !reported {
				rep.Findings = append(rep.Findings, Finding{
					Kind:     KindDuplicateName,
					Name:     rev.Name,
					Side:     "",
					Paths:    []string{changelogPath},
					Recorded: "",
					Actual:   "",
				})
				duplicateReported[rev.Name] = struct{}{}
			}
		}

		recorded[rev.Name] = struct{}{}

		disk, ok := onDisk[rev.Name]
		if !ok {
			rep.Findings = append(rep.Findings, Finding{
				Kind:     KindMissingFile,
				Name:     rev.Name,
				Side:     SideUp,
				Paths:    nil,
				Recorded: "",
				Actual:   "",
			})

			continue
		}

		rep.Findings = append(rep.Findings, checkSide(rev, SideUp, disk.UpPath)...)

		// A revision with no .down.sql is complete as it stands: there is
		// nothing to hash and nothing to drift.
		if disk.DownPath != "" {
			rep.Findings = append(rep.Findings, checkSide(rev, SideDown, disk.DownPath)...)
			rep.Findings = append(rep.Findings, checkRollbackReplay(rev.Name, disk.DownPath)...)
		}
	}

	for _, name := range sortedKeys(onDisk) {
		if _, ok := recorded[name]; !ok {
			rep.Findings = append(rep.Findings, Finding{
				Kind:     KindOrphanFile,
				Name:     name,
				Side:     SideUp,
				Paths:    []string{onDisk[name].UpPath},
				Recorded: "",
				Actual:   "",
			})
		}
	}

	return rep, nil
}

func checkSide(rev *domains.Migration, side Side, path string) []Finding {
	rec := recordedHash(rev, side)

	// An absent field and an empty string mean the same thing: unknown. Both
	// occur in the fleet, and neither means "hash of an empty file".
	if rec == "" {
		return []Finding{{
			Kind: KindUnknownHash, Name: rev.Name, Side: side,
			Paths: []string{path}, Recorded: "", Actual: "",
		}}
	}

	prefix, err := utils.HashPrefix(rec)
	if err != nil {
		return []Finding{{
			Kind: KindHashMismatch, Name: rev.Name, Side: side,
			Paths: []string{path}, Recorded: rec, Actual: "",
		}}
	}

	actual, err := utils.CalcByPath(prefix, path)
	if err != nil {
		return []Finding{{
			Kind: KindHashMismatch, Name: rev.Name, Side: side,
			Paths: []string{path}, Recorded: rec, Actual: "",
		}}
	}

	var out []Finding

	if actual != rec {
		out = append(out, Finding{
			Kind: KindHashMismatch, Name: rev.Name, Side: side,
			Paths: []string{path}, Recorded: rec, Actual: actual,
		})

		return out
	}

	if prefix == utils.H1Prefix {
		out = append(out, Finding{
			Kind: KindLegacyHash, Name: rev.Name, Side: side,
			Paths: []string{path}, Recorded: "", Actual: "",
		})
	}

	return out
}

// checkRollbackReplay reports a down migration that must run outside a
// transaction yet cannot safely be run twice.
func checkRollbackReplay(name, downPath string) []Finding {
	content, err := os.ReadFile(downPath)
	if err != nil {
		// Unreadable files are already reported by the hash checks.
		return nil
	}

	sql := string(content)
	if !sqltext.RequiresNoTransaction(sql) {
		return nil
	}

	unguarded := sqltext.UnguardedStatements(sql)
	if len(unguarded) == 0 {
		return nil
	}

	return []Finding{{
		Kind:     KindUnsafeRollbackReplay,
		Name:     name,
		Side:     SideDown,
		Paths:    []string{downPath},
		Recorded: "",
		Actual:   "",
	}}
}

func recordedHash(rev *domains.Migration, side Side) string {
	if rev.Hash == nil {
		return ""
	}

	if side == SideUp {
		return rev.Hash.Up
	}

	return rev.Hash.Down
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}

	sort.Strings(out)

	return out
}
