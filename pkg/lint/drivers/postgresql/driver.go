package postgresql

import (
	"context"
	"log/slog"

	"golang.org/x/sync/errgroup"

	"github.com/thegorangers/migraine/pkg/lint/drivers"
	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/visitors/layout"
)

type Driver struct {
	linters map[string]drivers.Linter
	logger  *slog.Logger
}

func NewDriver(settings map[string]any, logger *slog.Logger) *Driver {
	lintSettings := make(map[string]map[string]any, len(settings))

	for k, v := range settings {
		if result, ok := v.(map[string]any); ok {
			lintSettings[k] = result
		}
	}

	const layoutIndent = "layout.indent"

	const layoutEndOfFile = "layout.end_of_file"

	return &Driver{
		logger: logger,
		linters: map[string]drivers.Linter{
			layoutIndent: layout.NewIndent(
				layout.WithLogger(logger),
				layout.WithSettings(lintSettings[layoutIndent]),
			), // LT02
			layoutEndOfFile: layout.NewEndOfFile(
				layout.WithLogger(logger),
				layout.WithSettings(lintSettings[layoutEndOfFile]),
			), // LT12
		},
	}
}

func (d *Driver) Lint(ctx context.Context, input string) error {
	var group *errgroup.Group
	group, ctx = errgroup.WithContext(ctx)

	for key, value := range d.linters {
		group.Go(func() error {
			if err := value.Lint(ctx, input); err != nil {
				d.logger.ErrorContext(ctx, "linter error", slog.String("name", key))

				return err
			}

			d.logger.InfoContext(ctx, "linter OK", slog.String("name", key))

			return nil
		})
	}

	return group.Wait()
}
