package fmt

import (
	"fmt"
	"io"
	"log/slog"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	fmtuc "github.com/thegorangers/migraine/internal/usecases/fmt"
	"github.com/thegorangers/migraine/internal/utils"
)

const (
	CheckFlag  = "check"
	RehashFlag = "rehash"
)

// Exit codes for --check. They start at 10 on purpose: 1 already means "the
// command itself failed" (directory missing, changelog unparseable, bad
// usage), and teaching CI to treat 1 as routine would make it swallow those.
const (
	ExitNeedsFmt   = 10 // unknown hashes or unrecorded files — routine
	ExitRecomputed = 11 // a finalised hash changed — wants a human
	ExitMissing    = 12 // a changelog entry has no file on disk
)

// checkError carries an exit code out of RunE without printing a second
// message: the report has already been written to stdout.
type checkError struct{ code int }

func (e *checkError) Error() string { return "" }
func (e *checkError) ExitCode() int { return e.code }

// NewCommand creates the `migraine fmt` command.
func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "fmt"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:   commandName,
		Short: "Bring changelog.yml into agreement with the migration files on disk",
		Long: `Format walks migration files under --dir and updates changelog.yml so the
recorded hashes match what is on disk: unknown hashes are filled, files with
no entry are adopted, and hashes that no longer match are recomputed.

It never refuses. Recomputing the hash of an already finalised migration is
reported separately, because that is the one outcome worth a second look:
if the migration has been applied anywhere, the file and that database no
longer agree.

Use --check in CI to report without writing.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          runE(v),
	}

	cmd.Flags().Bool(CheckFlag, false, "Report what would change; do not write the file")
	cmd.Flags().Bool(RehashFlag, false, "Convert surviving h1 hashes to h2")
	cmd.Flags().StringP(consts.DirFlag, "d", consts.DefaultMigrationDir, "Migrations directory")

	if err := utils.BindFlags(v, cmd, CheckFlag, RehashFlag, consts.DirFlag); err != nil {
		return nil, err
	}

	return cmd, nil
}

func runE(v *viper.Viper) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		checkOnly := v.GetBool(CheckFlag)

		res, err := fmtuc.Format(
			cmd.Context(),
			v.GetString(consts.DirFlag),
			slog.Default(),
			fmtuc.WithCheckOnly(checkOnly),
			fmtuc.WithRehash(v.GetBool(RehashFlag)),
		)
		if err != nil {
			return err
		}

		report(cmd.OutOrStdout(), res, checkOnly)

		if !checkOnly {
			return nil
		}

		switch {
		case len(res.Missing) > 0:
			return &checkError{code: ExitMissing}
		case len(res.Recomputed) > 0:
			return &checkError{code: ExitRecomputed}
		case res.Changed():
			return &checkError{code: ExitNeedsFmt}
		}

		return nil
	}
}

func report(w io.Writer, res fmtuc.Result, checkOnly bool) {
	if !res.Changed() && len(res.Missing) == 0 {
		fmt.Fprintln(w, "changelog.yml agrees with the files on disk.")

		return
	}

	verb := map[bool]string{true: "would be", false: ""}[checkOnly]

	printNames(w, fmt.Sprintf("filled%s", suffix(verb)), res.Filled)
	printNames(w, fmt.Sprintf("added to changelog.yml%s", suffix(verb)), res.Added)
	printNames(w, fmt.Sprintf("rehashed h1 to h2%s", suffix(verb)), res.Rehashed)

	if len(res.Recomputed) > 0 {
		fmt.Fprintf(w, "\n  RECOMPUTED for finalised migrations — %d:\n", len(res.Recomputed))

		for _, r := range res.Recomputed {
			fmt.Fprintf(w, "    %-40s %-4s %s → %s\n", r.Name, r.Side, r.From, r.To)
		}

		fmt.Fprint(w, `
  Recomputing the hash of a finalised migration is safe only if it has never
  been applied. If it has, the file no longer matches what ran there, and the
  right move is a new migration instead.
`)
	}

	if len(res.Missing) > 0 {
		fmt.Fprintf(w, "\n  referenced in changelog.yml but missing on disk — %d:\n", len(res.Missing))

		for _, name := range res.Missing {
			fmt.Fprintf(w, "    %s\n", name)
		}
	}
}

func printNames(w io.Writer, title string, names []string) {
	if len(names) == 0 {
		return
	}

	fmt.Fprintf(w, "\n  %s — %d:\n", title, len(names))

	for _, name := range names {
		fmt.Fprintf(w, "    %s\n", name)
	}
}

func suffix(verb string) string {
	if verb == "" {
		return ""
	}

	return " (" + verb + ")"
}
