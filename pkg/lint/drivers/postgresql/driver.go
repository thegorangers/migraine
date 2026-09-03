package postgresql

import (
	"context"
	"iter"
	"log/slog"
	"maps"

	"go.uber.org/multierr"
	"golang.org/x/sync/errgroup"

	"github.com/thegorangers/migraine/pkg/lint/drivers"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/policy"
)

// @see:https://docs.sqlfluff.com/en/stable/reference/rules.html

const (
	// Layouts

	LayoutSpacing         = "layout.spacing"          // LT01
	LayoutIndent          = "layout.indent"           // LT02
	LayoutOperators       = "layout.operators"        // LT03
	LayoutCommas          = "layout.commas"           // LT04
	LayoutLongLines       = "layout.long_lines"       // LT05
	LayoutFunctions       = "layout.functions"        // LT06
	LayoutCTEBracket      = "layout.cte_bracket"      // LT07
	LayoutCTENewline      = "layout.cte_newline"      // LT08
	LayoutSelectTargets   = "layout.select_targets"   // LT09
	LayoutSelectModifiers = "layout.select_modifiers" // LT10
	LayoutSetOperators    = "layout.set_operators"    // LT11
	LayoutEndOfFile       = "layout.end_of_file"      // LT12
	LayoutStartOfFile     = "layout.start_of_file"    // LT13
	LayoutKeywordNewline  = "layout.keyword_newline"  // LT14
	LayoutNewlines        = "layout.newlines"         // LT15

	// Policies — workspace HARD RULE enforcement. Opt-in via the linters:
	// config OR via the --strict CLI flag (force-enables all PG* rules).

	PolicyNoDML            = "policy.no_dml"             // PG01
	PolicyNoTriggers       = "policy.no_triggers"        // PG02
	PolicyNoStoredRoutines = "policy.no_stored_routines" // PG03
)

// PolicyLinters is the list of policy rule keys force-enabled by --strict.
// Exposed so cmd/cli/lint can populate the settings map without duplicating
// the string constants.
//
//nolint:gochecknoglobals // a fixed list, exported so callers need not restate it
var PolicyLinters = []string{
	PolicyNoDML,
	PolicyNoTriggers,
	PolicyNoStoredRoutines,
}

type Driver struct {
	linters map[string]drivers.Linter
	enabled iter.Seq[string]
	logger  *slog.Logger
}

func NewDriver(settings map[string]map[string]any, logger *slog.Logger) *Driver {
	return &Driver{
		logger:  logger,
		enabled: maps.Keys(settings),
		linters: map[string]drivers.Linter{
			LayoutSpacing: layout.NewSpacing(
				layout.WithLogger(logger.With("linter", LayoutSpacing)),
				layout.WithSettings(settings[LayoutSpacing]),
			),
			LayoutIndent: layout.NewIndent(
				layout.WithLogger(logger.With("linter", LayoutIndent)),
				layout.WithSettings(settings[LayoutIndent]),
			),
			LayoutOperators: layout.NewOperators(
				layout.WithLogger(logger.With("linter", LayoutOperators)),
				layout.WithSettings(settings[LayoutOperators]),
			),
			LayoutCommas: layout.NewCommas(
				layout.WithLogger(logger.With("linter", LayoutCommas)),
				layout.WithSettings(settings[LayoutCommas]),
			),
			LayoutLongLines: layout.NewLongLines(
				layout.WithLogger(logger.With("linter", LayoutLongLines)),
				layout.WithSettings(settings[LayoutLongLines]),
			),
			LayoutFunctions: layout.NewFunctions(
				layout.WithLogger(logger.With("linter", LayoutFunctions)),
				layout.WithSettings(settings[LayoutFunctions]),
			),
			LayoutCTEBracket: layout.NewCTEBracket(
				layout.WithLogger(logger.With("linter", LayoutCTEBracket)),
				layout.WithSettings(settings[LayoutCTEBracket]),
			),
			LayoutCTENewline: layout.NewCTENewline(
				layout.WithLogger(logger.With("linter", LayoutCTENewline)),
				layout.WithSettings(settings[LayoutCTENewline]),
			),
			LayoutSelectTargets: layout.NewSelectTargets(
				layout.WithLogger(logger.With("linter", LayoutSelectTargets)),
				layout.WithSettings(settings[LayoutSelectTargets]),
			),
			LayoutSelectModifiers: layout.NewSelectModifiers(
				layout.WithLogger(logger.With("linter", LayoutSelectModifiers)),
				layout.WithSettings(settings[LayoutSelectModifiers]),
			),
			LayoutSetOperators: layout.NewSetOperators(
				layout.WithLogger(logger.With("linter", LayoutSetOperators)),
				layout.WithSettings(settings[LayoutSetOperators]),
			),
			LayoutEndOfFile: layout.NewEndOfFile(
				layout.WithLogger(logger.With("linter", LayoutEndOfFile)),
				layout.WithSettings(settings[LayoutEndOfFile]),
			),
			LayoutStartOfFile: layout.NewStartOfFile(
				layout.WithLogger(logger.With("linter", LayoutStartOfFile)),
				layout.WithSettings(settings[LayoutStartOfFile]),
			),
			LayoutKeywordNewline: layout.NewKeywordNewline(
				layout.WithLogger(logger.With("linter", LayoutKeywordNewline)),
				layout.WithSettings(settings[LayoutKeywordNewline]),
			),
			LayoutNewlines: layout.NewNewlines(
				layout.WithLogger(logger.With("linter", LayoutNewlines)),
				layout.WithSettings(settings[LayoutNewlines]),
			),
			PolicyNoDML: policy.NewNoDML(
				policy.WithLogger(logger.With("linter", PolicyNoDML)),
				policy.WithSettings(settings[PolicyNoDML]),
			),
			PolicyNoTriggers: policy.NewNoTriggers(
				policy.WithLogger(logger.With("linter", PolicyNoTriggers)),
				policy.WithSettings(settings[PolicyNoTriggers]),
			),
			PolicyNoStoredRoutines: policy.NewNoStoredRoutines(
				policy.WithLogger(logger.With("linter", PolicyNoStoredRoutines)),
				policy.WithSettings(settings[PolicyNoStoredRoutines]),
			),
		},
	}
}

func (d *Driver) Lint(ctx context.Context, path, input string) error {
	var group *errgroup.Group

	group, ctx = errgroup.WithContext(ctx)

	for key := range d.enabled {
		lint, ok := d.linters[key]
		if !ok {
			d.logger.WarnContext(ctx, "linter unsupported or not implemented yet", slog.String("name", key))

			continue
		}

		group.Go(func() error {
			err := lint.Lint(ctx, input)
			if err != nil {
				errs := multierr.Errors(err)
				for i := range errs {
					d.logger.ErrorContext(ctx,
						errs[i].Error(),
						slog.String("file", path),
						slog.String("linter", key),
					)
				}

				return err
			}

			d.logger.DebugContext(ctx,
				"linter OK",
				slog.String("file", path),
				slog.String("linter", key),
			)

			return nil
		})
	}

	return group.Wait()
}
