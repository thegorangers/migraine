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
	layoutSpacing         = "layout.spacing"          // LT01
	layoutIndent          = "layout.indent"           // LT02
	layoutOperators       = "layout.operators"        // LT03
	layoutCommas          = "layout.commas"           // LT04
	layoutLongLines       = "layout.long_lines"       // LT05
	layoutFunctions       = "layout.functions"        // LT06
	layoutCTEBracket      = "layout.cte_bracket"      // LT07
	layoutCTENewline      = "layout.cte_newline"      // LT08
	layoutSelectTargets   = "layout.select_targets"   // LT09
	layoutSelectModifiers = "layout.select_modifiers" // LT10
	layoutSetOperators    = "layout.set_operators"    // LT11
	layoutEndOfFile       = "layout.end_of_file"      // LT12
	layoutStartOfFile     = "layout.start_of_file"    // LT13
	layoutKeywordNewline  = "layout.keyword_newline"  // LT14
	layoutNewlines        = "layout.newlines"         // LT15

	// Policies — workspace HARD RULE enforcement. Opt-in via the linters:
	// config OR via the --strict CLI flag (force-enables all PG* rules).
	policyNoDML            = "policy.no_dml"             // PG01
	policyNoTriggers       = "policy.no_triggers"        // PG02
	policyNoStoredRoutines = "policy.no_stored_routines" // PG03
)

// PolicyLinters is the list of policy rule keys force-enabled by --strict.
// Exposed so cmd/cli/lint can populate the settings map without duplicating
// the string constants.
var PolicyLinters = []string{
	policyNoDML,
	policyNoTriggers,
	policyNoStoredRoutines,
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
			layoutSpacing: layout.NewSpacing(
				layout.WithLogger(logger.With("linter", layoutSpacing)),
				layout.WithSettings(settings[layoutSpacing]),
			),
			layoutIndent: layout.NewIndent(
				layout.WithLogger(logger.With("linter", layoutIndent)),
				layout.WithSettings(settings[layoutIndent]),
			),
			layoutOperators: layout.NewOperators(
				layout.WithLogger(logger.With("linter", layoutOperators)),
				layout.WithSettings(settings[layoutOperators]),
			),
			layoutCommas: layout.NewCommas(
				layout.WithLogger(logger.With("linter", layoutCommas)),
				layout.WithSettings(settings[layoutCommas]),
			),
			layoutLongLines: layout.NewLongLines(
				layout.WithLogger(logger.With("linter", layoutLongLines)),
				layout.WithSettings(settings[layoutLongLines]),
			),
			layoutFunctions: layout.NewFunctions(
				layout.WithLogger(logger.With("linter", layoutFunctions)),
				layout.WithSettings(settings[layoutFunctions]),
			),
			layoutCTEBracket: layout.NewCTEBracket(
				layout.WithLogger(logger.With("linter", layoutCTEBracket)),
				layout.WithSettings(settings[layoutCTEBracket]),
			),
			layoutCTENewline: layout.NewCTENewline(
				layout.WithLogger(logger.With("linter", layoutCTENewline)),
				layout.WithSettings(settings[layoutCTENewline]),
			),
			layoutSelectTargets: layout.NewSelectTargets(
				layout.WithLogger(logger.With("linter", layoutSelectTargets)),
				layout.WithSettings(settings[layoutSelectTargets]),
			),
			layoutSelectModifiers: layout.NewSelectModifiers(
				layout.WithLogger(logger.With("linter", layoutSelectModifiers)),
				layout.WithSettings(settings[layoutSelectModifiers]),
			),
			layoutSetOperators: layout.NewSetOperators(
				layout.WithLogger(logger.With("linter", layoutSetOperators)),
				layout.WithSettings(settings[layoutSetOperators]),
			),
			layoutEndOfFile: layout.NewEndOfFile(
				layout.WithLogger(logger.With("linter", layoutEndOfFile)),
				layout.WithSettings(settings[layoutEndOfFile]),
			),
			layoutStartOfFile: layout.NewStartOfFile(
				layout.WithLogger(logger.With("linter", layoutStartOfFile)),
				layout.WithSettings(settings[layoutStartOfFile]),
			),
			layoutKeywordNewline: layout.NewKeywordNewline(
				layout.WithLogger(logger.With("linter", layoutKeywordNewline)),
				layout.WithSettings(settings[layoutKeywordNewline]),
			),
			layoutNewlines: layout.NewNewlines(
				layout.WithLogger(logger.With("linter", layoutNewlines)),
				layout.WithSettings(settings[layoutNewlines]),
			),
			policyNoDML: policy.NewNoDML(
				policy.WithLogger(logger.With("linter", policyNoDML)),
				policy.WithSettings(settings[policyNoDML]),
			),
			policyNoTriggers: policy.NewNoTriggers(
				policy.WithLogger(logger.With("linter", policyNoTriggers)),
				policy.WithSettings(settings[policyNoTriggers]),
			),
			policyNoStoredRoutines: policy.NewNoStoredRoutines(
				policy.WithLogger(logger.With("linter", policyNoStoredRoutines)),
				policy.WithSettings(settings[policyNoStoredRoutines]),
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
			if err := lint.Lint(ctx, input); err != nil {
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
