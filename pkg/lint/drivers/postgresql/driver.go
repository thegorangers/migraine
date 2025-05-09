package postgresql

import (
	"context"
	"iter"
	"log/slog"
	"maps"

	"golang.org/x/sync/errgroup"

	"github.com/thegorangers/migraine/pkg/lint/drivers"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/layout"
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
)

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
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutSpacing]),
			),
			layoutIndent: layout.NewIndent(
				layout.WithLogger(logger.With("linter", layoutIndent)),
				layout.WithSettings(settings[layoutIndent]),
			),
			layoutOperators: layout.NewOperators(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutOperators]),
			),
			layoutCommas: layout.NewCommas(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutCommas]),
			),
			layoutLongLines: layout.NewLongLines(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutLongLines]),
			),
			layoutFunctions: layout.NewFunctions(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutFunctions]),
			),
			layoutCTEBracket: layout.NewCTEBracket(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutCTEBracket]),
			),
			layoutCTENewline: layout.NewCTENewline(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutCTENewline]),
			),
			layoutSelectTargets: layout.NewSelectTargets(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutSelectTargets]),
			),
			layoutSelectModifiers: layout.NewSelectModifiers(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutSelectModifiers]),
			),
			layoutSetOperators: layout.NewSetOperators(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutSetOperators]),
			),
			layoutEndOfFile: layout.NewEndOfFile(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutEndOfFile]),
			),
			layoutStartOfFile: layout.NewStartOfFile(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutStartOfFile]),
			),
			layoutKeywordNewline: layout.NewKeywordNewline(
				layout.WithLogger(logger),
				layout.WithSettings(settings[layoutKeywordNewline]),
			),
		},
	}
}

func (d *Driver) Lint(ctx context.Context, path, input string) error {
	var group *errgroup.Group
	group, ctx = errgroup.WithContext(ctx)

	for key := range d.enabled {
		if lint, ok := d.linters[key]; ok {
			group.Go(func() error {
				if err := lint.Lint(ctx, input); err != nil {
					d.logger.ErrorContext(ctx,
						"linter error",
						slog.String("file", path),
						slog.String("name", key),
						slog.Any("error", err),
					)

					return err
				}

				d.logger.InfoContext(ctx,
					"linter OK",
					slog.String("file", path),
					slog.String("name", key),
				)

				return nil
			})
		} else {
			d.logger.WarnContext(ctx, "linter unsupported or not implemented yet", slog.String("name", key))
		}
	}

	return group.Wait()
}
