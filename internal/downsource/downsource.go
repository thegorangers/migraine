// Package downsource decides where the text of a down migration comes from.
//
// Undoing migration N needs N's down migration, and N was introduced by a
// release later than the one being rolled back to — so the artifact being
// deployed does not contain it. Two things can: an archive of the catalogue
// that was actually applied, mounted by the operator, and the copy migraine
// snapshotted into the revisions table when it applied the migration.
//
// The archive is preferred. It holds the file that went through review and
// can be corrected with a commit; the snapshot was frozen at apply time and
// can only be corrected with SQL against a live database.
package downsource

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/thegorangers/migraine/internal/sqltext"
	"github.com/thegorangers/migraine/internal/utils"
)

// DefaultHistoryDir is where the operator mounts the archived catalogue.
//
// It is a convention rather than a flag the operator passes: an unknown flag
// would break every deployment still running an older migraine image, while a
// mounted directory an older binary does not look at costs nothing.
const DefaultHistoryDir = "/work/history"

// Origin says which source answered.
type Origin string

const (
	OriginHistory  Origin = "history"
	OriginSnapshot Origin = "snapshot"
)

// Resolved is the SQL to run and where it came from.
type Resolved struct {
	SQL    string
	Origin Origin
	// Note explains a fallback that happened for a reason other than the
	// documented one. Falling back because no archive is mounted is ordinary
	// and silent; falling back because the archive was there and unusable is
	// not, and the caller has a logger to say so.
	Note string
}

// Request names one migration to be rolled back and the snapshot recorded for
// it, which may be empty.
type Request struct {
	Name     string
	Snapshot string
}

// ErrNoRollback reports that neither source holds runnable statements.
var ErrNoRollback = errors.New("no rollback available")

// Resolve returns the down migration for name, preferring the archive.
func Resolve(historyDir, name, snapshot string) (Resolved, error) {
	sql, ok, note := fromHistory(historyDir, name)
	if ok {
		if !sqltext.HasStatements(sql) {
			return Resolved{}, fmt.Errorf(
				"%w for %s: the down migration in the archived catalogue contains no statements",
				ErrNoRollback, name,
			)
		}

		return Resolved{SQL: sql, Origin: OriginHistory, Note: ""}, nil
	}

	// The same check applies to the snapshot. Whichever source answers, text
	// that runs nothing would retire the revision record and report success
	// with the schema untouched.
	if !sqltext.HasStatements(snapshot) {
		return Resolved{}, fmt.Errorf(
			"%w for %s: no down migration in the archived catalogue, and the recorded one contains no statements",
			ErrNoRollback, name,
		)
	}

	return Resolved{SQL: snapshot, Origin: OriginSnapshot, Note: note}, nil
}

// ResolveAll resolves a whole rollback set and refuses to serve it from two
// different sources unless told otherwise.
//
// A partially covered archive is what a pruned catalogue looks like — CI
// suggests pruning old migration versions when the payload grows. Rolling
// half the set back from reviewed files and half from frozen snapshots,
// without saying so, is the same "half done" refused elsewhere.
func ResolveAll(historyDir string, requests []Request, allowMixed bool) (map[string]Resolved, error) {
	out := make(map[string]Resolved, len(requests))

	var missingFromHistory []string

	for _, req := range requests {
		resolved, err := Resolve(historyDir, req.Name, req.Snapshot)
		if err != nil {
			return nil, err
		}

		if resolved.Origin == OriginSnapshot {
			missingFromHistory = append(missingFromHistory, req.Name)
		}

		out[req.Name] = resolved
	}

	if allowMixed || len(missingFromHistory) == 0 || len(missingFromHistory) == len(requests) {
		return out, nil
	}

	sort.Strings(missingFromHistory)

	return nil, fmt.Errorf(
		"the archived catalogue covers only part of this rollback: %v have no down migration in it, "+
			"so they would be rolled back from the copy recorded at apply time while the rest run "+
			"reviewed files. This is what a pruned catalogue looks like",
		missingFromHistory,
	)
}

// fromHistory reads a down migration out of the archived catalogue.
//
// The third return value carries a reason when the archive was present but
// could not answer, which is not the same thing as no archive being mounted:
// both end at the snapshot, and only one of them is expected.
func fromHistory(dir, name string) (sql string, found bool, note string) {
	if dir == "" {
		return "", false, ""
	}

	if _, err := os.Stat(dir); err != nil {
		return "", false, ""
	}

	path, err := utils.FindFile(dir, name+".down.sql")
	if err != nil {
		// Not being in the archive is ordinary: a catalogue only holds the
		// migrations of its own release.
		return "", false, ""
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return "", false, fmt.Sprintf(
			"the archived catalogue holds a down migration for %s at %s but it could not be read: %v",
			name, path, err)
	}

	return string(content), true, ""
}
