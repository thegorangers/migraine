package layout

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

type Functions struct {
	opts options

	builtinFuncSet map[string]struct{}
}

func NewFunctions(opts ...Option) *Functions {
	f := &Functions{
		opts: defaultOptions(),

		builtinFuncSet: map[string]struct{}{
			"COUNT":      {},
			"SUM":        {},
			"AVG":        {},
			"MIN":        {},
			"MAX":        {},
			"ROW_NUMBER": {},
		},
	}

	for _, opt := range opts {
		opt.apply(&f.opts)
	}

	return f
}

func (i *Functions) Lint(ctx context.Context, input string) error {
	const lintCode = "LT06"
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()

	var err error
	tokens := stream.GetAllTokens()
	for key := range tokens {
		switch tokens[key].GetTokenType() {
		case parser.PostgreSQLLexerIdentifier:
			if _, ok := i.builtinFuncSet[strings.ToUpper(tokens[key].GetText())]; !ok {
				continue
			}

			if len(tokens)-1 >= key+1 && tokens[key+1].GetTokenType() != parser.PostgreSQLLexerOPEN_PAREN {
				err = multierr.Append(err, fmt.Errorf(
					errFormat,
					tokens[key+1].GetLine(),
					tokens[key+1].GetColumn()+1,
					lintCode,
					ErrHasSpaceAfterFunction,
				))
			}
		}
	}

	return err
}
