package create

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/thegorangers/migraine/internal/integrity"
)

const (
	// versionFileName holds the release the catalogue is currently building,
	// and names the directory new migrations belong in.
	versionFileName = "VERSION"

	// minCounterWidth is the width a new name is padded to when the catalogue
	// does not already use a wider one. Existing files are never renamed:
	// renaming an applied migration is precisely what integrity checking
	// exists to catch.
	minCounterWidth = 4
)

// counterPattern matches a leading counter. A migration named by a timestamp
// carries fourteen digits, so the upper bound is what keeps
// 20260816230419_stage from being read as a counter and moving the whole
// service onto the scheme this convention exists to leave.
var counterPattern = regexp.MustCompile(`^(\d{1,6})_`)

// versionDir reports the directory a new migration belongs in, relative to
// migrationDir, and "" for the root.
//
// A missing VERSION file is not an error: services that never adopted the
// per-release layout keep creating migrations at the top level, exactly as
// before.
func versionDir(migrationDir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(migrationDir, versionFileName))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}

		return "", fmt.Errorf("failed to read %s: %w", versionFileName, err)
	}

	// VERSION is written by hand as often as by a script; take the first
	// non-empty line and trim it rather than trusting its whitespace.
	for _, line := range strings.Split(string(raw), "\n") {
		if v := strings.TrimSpace(line); v != "" {
			return v, nil
		}
	}

	return "", nil
}

// nextCounter returns the counter for the next migration: one past the
// highest already used anywhere under migrationDir.
//
// The maximum spans the whole tree, not the destination directory. catalog
// restarts numbering in each version directory, which is how a catalogue ends
// up with two files named 0001_init — a collision lint reports as a duplicate
// and apply cannot order.
func nextCounter(migrationDir string) (counter, width int, err error) {
	// A catalogue that is not there yet holds no counters. Scan treats a
	// missing directory as a broken invocation, which is right when it is
	// verifying one and wrong here: creating the first migration of a service
	// is exactly the call that arrives before the directory exists.
	if _, statErr := os.Stat(migrationDir); os.IsNotExist(statErr) {
		return 1, minCounterWidth, nil
	}

	found, _, err := integrity.Scan(migrationDir)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to scan migrations: %w", err)
	}

	maximum, width := 0, minCounterWidth

	for name := range found {
		m := counterPattern.FindStringSubmatch(name)
		if m == nil {
			continue
		}

		n, convErr := strconv.Atoi(m[1])
		if convErr != nil {
			continue
		}

		if n > maximum {
			maximum = n
		}

		// apply orders migrations by name, so a name narrower than the ones
		// beside it sorts wrong the moment the counter passes the narrower
		// width: 0007 runs before 000010. Match the widest already in use.
		if w := len(m[1]); w > width {
			width = w
		}
	}

	return maximum + 1, width, nil
}

// conventionalName builds the file basename for a new migration.
func conventionalName(counter, width int, migrationName string) string {
	return fmt.Sprintf("%0*d_%s", width, counter, migrationName)
}
