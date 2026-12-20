package integrity

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// Severity says what a class of finding does to the exit code.
type Severity string

const (
	SeverityError  Severity = "error"
	SeverityWarn   Severity = "warn"
	SeverityIgnore Severity = "ignore"
)

// ParseSeverity converts a configured value into a Severity, rejecting
// anything it does not recognise.
//
// Rejecting matters more than it looks: an unrecognised value is neither
// SeverityError nor SeverityIgnore, so it would print findings and still let
// the command exit 0. A typo in CI would switch the gate off while looking
// like it was configured.
func ParseSeverity(raw string) (Severity, error) {
	switch Severity(raw) {
	case SeverityError:
		return SeverityError, nil
	case SeverityWarn:
		return SeverityWarn, nil
	case SeverityIgnore:
		return SeverityIgnore, nil
	default:
		return "", fmt.Errorf("unknown severity %q: expected %s, %s or %s",
			raw, SeverityError, SeverityWarn, SeverityIgnore)
	}
}

// Policy maps findings to severities. Zero value is not usable; use
// DefaultPolicy or ApplyPolicy.
type Policy struct {
	MissingHash          Severity
	HashMismatch         Severity
	UnsafeRollbackReplay Severity
}

// DefaultPolicy fails on anything that means the directory disagrees with
// itself, so a service needs no config file to be protected — the operator's
// pod never receives one.
func DefaultPolicy() Policy {
	return Policy{
		MissingHash:          SeverityError,
		HashMismatch:         SeverityError,
		UnsafeRollbackReplay: SeverityError,
	}
}

// ApplyPolicy is what apply checks a migration directory against, and it is
// deliberately not DefaultPolicy.
//
// The difference is where the finding can be fixed: a repository, where every
// one of these is fixable before the change lands, against a pod whose
// /work/migrations is an EmptyDir unpacked from a ConfigMap and dies with the
// Job, where nothing found can be fixed at all. By the time a production
// artifact is built, fmt has already run in the repository, so an unfilled
// hash means the artifact was never finalised and stops the deploy just like
// a stale hash or a skipped migration. Only findings that say nothing about
// whether the forward migration matches its record still warn.
func ApplyPolicy() Policy {
	return Policy{
		// The one state that is always a mistake, and the reason this check
		// exists at all: applying a file that is not the file whose hash was
		// recorded.
		HashMismatch: SeverityError,
		// fmt fills hashes before the production artifact is built; an
		// unfilled hash here means an unfinished catalogue reached apply.
		MissingHash: SeverityError,
		// Says nothing about whether this migration can be applied forward.
		UnsafeRollbackReplay: SeverityWarn,
	}
}

// Severity reports what this policy does about a kind of finding.
func (p Policy) Severity(k Kind) Severity {
	switch k {
	case KindUnknownHash:
		return p.MissingHash
	case KindHashMismatch:
		return p.HashMismatch
	case KindUnsafeRollbackReplay:
		return p.UnsafeRollbackReplay
	// A file with no entry, an entry with no file and two files claiming one
	// name are broken states rather than policy choices: there is no reading
	// of them that is merely a preference. Under apply the alternative to
	// stopping is silently not applying a migration, so they stay errors
	// there too.
	case KindOrphanFile, KindMissingFile, KindDuplicateName:
		return SeverityError
	case KindLegacyHash:
		return SeverityWarn
	default:
		return SeverityWarn
	}
}

// Render writes the report and returns whether anything was fatal.
func (r *Report) Render(w io.Writer, p Policy) bool {
	var failed bool

	for i := range r.Findings {
		f := r.Findings[i]

		sev := p.Severity(f.Kind)
		if sev == SeverityIgnore {
			continue
		}

		if sev == SeverityError {
			failed = true
		}

		fmt.Fprint(w, describe(f, sev))
	}

	if legacy := r.Names(KindLegacyHash); len(legacy) > 0 {
		fmt.Fprintf(w, "\nwarning: %d revision(s) still recorded with the legacy h1 hash.\n"+
			"  h1 ignores whitespace inside string literals and mangles UTF-8, so it\n"+
			"  verifies weakly. Convert with: migraine fmt --rehash\n", len(legacy))
	}

	return failed
}

func describe(f Finding, sev Severity) string {
	var b strings.Builder

	switch f.Kind {
	case KindHashMismatch:
		fmt.Fprintf(&b, "%s: migration file %q changed, but its hash in changelog.yml was not recomputed\n",
			sev, f.Name+"."+string(f.Side)+".sql")
		fmt.Fprintf(&b, "  on disk:       %s\n  changelog.yml: %s\n", f.Actual, f.Recorded)
		fmt.Fprint(&b, "\n  If the edit was deliberate, run: migraine fmt\n"+
			"  If you did not mean to touch this migration, restore the file — the\n"+
			"  change may belong in a new one: migraine create <name>\n\n")

	case KindUnknownHash:
		fmt.Fprintf(&b, "%s: migration %q has no %s hash yet\n", sev, f.Name, f.Side)
		fmt.Fprint(&b, "  Run migraine fmt before committing and building the production artifact.\n\n")

	case KindOrphanFile:
		fmt.Fprintf(&b, "%s: migration file %q has no entry in changelog.yml\n", sev, path(f))
		fmt.Fprint(&b, "  This is what a lost merge hunk or a copied file looks like.\n"+
			"  Run migraine fmt — the entry will be added.\n\n")

	case KindMissingFile:
		fmt.Fprintf(&b, "%s: changelog.yml lists %q, but no .up.sql exists on disk\n\n", sev, f.Name)

	case KindDuplicateName:
		fmt.Fprintf(&b, "%s: two migrations share the name %q\n", sev, f.Name)

		paths := append([]string(nil), f.Paths...)
		sort.Strings(paths)

		for _, p := range paths {
			fmt.Fprintf(&b, "  %s\n", p)
		}

		fmt.Fprint(&b, "  Migration names must be unique across the whole directory,\n"+
			"  including version subdirectories.\n\n")

	case KindUnsafeRollbackReplay:
		fmt.Fprintf(&b, "%s: rollback of %q cannot run in a transaction and is not safe to repeat\n", sev, f.Name)
		fmt.Fprintf(&b, "  %s\n", path(f))
		fmt.Fprint(&b, "\n  Statements such as CONCURRENTLY run outside a transaction, so this\n"+
			"  rollback cannot be committed together with its bookkeeping. If it fails\n"+
			"  in between, the only way forward is running it again.\n"+
			"  Add existence guards: DROP ... IF EXISTS, CREATE ... IF NOT EXISTS.\n\n")

	case KindLegacyHash:
		// Summarised once at the end rather than repeated per revision.
		return ""
	}

	return b.String()
}

func path(f Finding) string {
	if len(f.Paths) > 0 {
		return f.Paths[0]
	}

	return f.Name
}
