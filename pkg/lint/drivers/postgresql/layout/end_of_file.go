package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

type EndOfFile struct {
	opts options
}

func NewEndOfFile(opts ...Option) *EndOfFile {
	eof := &EndOfFile{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&eof.opts)
	}

	return eof
}

func (i *EndOfFile) Lint(ctx context.Context, input string) error {
	const lintCode = "LT12"
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()

	var err error

	tokens := stream.GetAllTokens()
	if len(tokens) < 2 {
		return nil
	}

	if last := tokens[len(tokens)-2]; last.GetTokenType() != parser.PostgreSQLLexerNewline {
		err = multierr.Append(err, fmt.Errorf(
			errFormat,
			last.GetLine(),
			last.GetColumn()+1,
			lintCode,
			ErrMissingNewline,
		))
	}

	return err
}
