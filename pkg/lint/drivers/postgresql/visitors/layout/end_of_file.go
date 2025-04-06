package layout

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

var ErrMissingNewline = errors.New("files must end with a single trailing newline")

type EndOfFile struct {
	*parser.BasePostgreSQLParserVisitor
	logger *slog.Logger
}

func NewEndOfFile(logger *slog.Logger) *EndOfFile {
	return &EndOfFile{logger: logger} // TODO вынести в опции
}

func (i *EndOfFile) Lint(ctx context.Context, input string) error {
	i.logger.DebugContext(ctx, "input data", slog.String("input", input))

	switch {
	case
		strings.HasSuffix(input, "\n"),
		strings.HasSuffix(input, "\r\n"),
		strings.HasSuffix(input, "\r"):
		return nil
	}

	return ErrMissingNewline
}
