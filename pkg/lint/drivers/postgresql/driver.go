package postgresql

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/thegorangers/migraine/pkg/lint/drivers/postgresql/visitors/layout"
)

type Linter interface {
	Lint(context.Context, string) error
}

type Driver struct {
	linters map[string]Linter
}

func NewDriver() *Driver {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: true, Level: slog.LevelDebug,
	})) // TODO сеттить извне

	return &Driver{
		linters: map[string]Linter{
			"layout.indent": layout.NewIndent(map[string]any{
				"indent_unit":    "space",
				"tab_space_size": 4,
			}, logger), // LT02
			"layout.end_of_file": layout.NewEndOfFile(logger), // LT12
		},
	}
}

func (d *Driver) Lint(_ context.Context, name string) (Linter, error) {
	if l, ok := d.linters[name]; ok {
		return l, nil
	}

	return nil, fmt.Errorf("lint %s is unimplemented yet for %T", name, d)
}
