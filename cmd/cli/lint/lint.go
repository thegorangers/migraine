package lint

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/thegorangers/migraine/internal/consts"
	"github.com/thegorangers/migraine/internal/integrity"
	"github.com/thegorangers/migraine/internal/utils"
	"github.com/thegorangers/migraine/pkg/lint"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql"
)

const (
	StrictFlag = "strict"

	// Severity overrides are flags as well as config keys because the config
	// keys contain a dot: `export MIGRAINE_INTEGRITY.MISSING_HASH=warn` is not
	// a valid identifier in a POSIX shell, so a shell-driven CI cannot set
	// them through the environment at all.

	MissingHashFlag  = "missing-hash"
	HashMismatchFlag = "hash-mismatch"
)

type ExecuteCommand func(cmd *cobra.Command, _ []string) error

func NewCommand(v *viper.Viper) (*cobra.Command, error) {
	const commandName = "lint"

	//nolint:exhaustruct
	cmd := &cobra.Command{
		Use:           commandName,
		Short:         "Check migrations",
		RunE:          runE(v),
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	cmd.Flags().Bool(StrictFlag, false, "Strict migration check")
	cmd.Flags().String(MissingHashFlag, "", "Severity for a revision with no hash yet: error|warn|ignore")
	cmd.Flags().String(
		HashMismatchFlag, "",
		"Severity for a file that changed without its hash being recomputed: error|warn|ignore",
	)
	cmd.Flags().StringP(consts.DirFlag, "d", consts.DefaultMigrationDir, "Directory containing migrations")

	err := utils.BindFlags(v, cmd, StrictFlag, MissingHashFlag, HashMismatchFlag, consts.DirFlag)
	if err != nil {
		return nil, err
	}

	return cmd, nil
}

func runE(v *viper.Viper) ExecuteCommand {
	return func(cmd *cobra.Command, _ []string) error {
		// The integrity check runs first and always: it needs no database and
		// no config, so it behaves the same on a laptop, in CI and inside the
		// operator's pod. It is deliberately not one of the `linters:` rules,
		// which are opt-in — only 2 of 15 services ship a migraine.yaml.
		err := checkIntegrity(cmd, v)
		if err != nil {
			return err
		}

		var lintSettings map[string]map[string]any

		err = v.UnmarshalKey("linters", &lintSettings)
		if err != nil {
			return err
		}

		// --strict force-enables every policy linter regardless of the
		// linters: config. Without --strict, policies only run when the
		// user opts in via config (same semantics as layout rules).
		if v.GetBool(StrictFlag) {
			if lintSettings == nil {
				lintSettings = make(map[string]map[string]any)
			}

			for _, key := range postgresql.PolicyLinters {
				if _, ok := lintSettings[key]; !ok {
					lintSettings[key] = map[string]any{}
				}
			}
		}

		linter := lint.NewLinter(
			lint.WithDirectory(v.GetString(consts.DirFlag)),
			lint.WithDriver("postgresql", postgresql.NewDriver(lintSettings, slog.Default())),
			lint.WithLogger(slog.Default()),
		)

		err = linter.Lint(cmd.Context())
		if err != nil {
			return err
		}

		slog.Default().InfoContext(cmd.Context(), "Lint complete successfully!")

		return nil
	}
}

func checkIntegrity(cmd *cobra.Command, v *viper.Viper) error {
	dir := v.GetString(consts.DirFlag)

	policy, overridden, err := integrityPolicy(v)
	if err != nil {
		return err
	}

	// An override that weakens the check has to announce itself. Viper's
	// AutomaticEnv resolves MIGRAINE_INTEGRITY.HASH_MISMATCH, and that is a
	// valid variable name in Kubernetes, so the gate can be switched off from
	// outside the repository — silently, unless we say so.
	for _, line := range overridden {
		fmt.Fprintln(cmd.OutOrStdout(), line)
	}

	report, err := integrity.Inspect(dir, filepath.Join(dir, consts.ChangeLogFileName))
	if err != nil {
		return err
	}

	if report.Render(cmd.OutOrStdout(), policy) {
		return errors.New("migration directory integrity check failed")
	}

	return nil
}

func integrityPolicy(v *viper.Viper) (integrity.Policy, []string, error) {
	policy := integrity.DefaultPolicy()

	var notes []string

	for _, s := range []struct {
		key    string
		flag   string
		target *integrity.Severity
	}{
		{"integrity.missing_hash", MissingHashFlag, &policy.MissingHash},
		{"integrity.hash_mismatch", HashMismatchFlag, &policy.HashMismatch},
	} {
		// The flag wins over the config key: it is the only route a
		// shell-based CI can use.
		raw := v.GetString(s.flag)
		if raw == "" {
			raw = v.GetString(s.key)
		}

		if raw == "" {
			continue
		}

		sev, err := integrity.ParseSeverity(raw)
		if err != nil {
			return policy, nil, fmt.Errorf("%s: %w", s.key, err)
		}

		if sev == *s.target {
			continue
		}

		*s.target = sev
		notes = append(notes, fmt.Sprintf("note: %s = %s (relaxed from the default)", s.key, sev))
	}

	return policy, notes, nil
}
