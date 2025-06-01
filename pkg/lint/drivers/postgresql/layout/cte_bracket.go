package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

type CTEBracket struct {
	opts options
}

func NewCTEBracket(opts ...Option) *CTEBracket {
	cte := &CTEBracket{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&cte.opts)
	}

	return cte
}

// Lint ...
func (i *CTEBracket) Lint(ctx context.Context, input string) error {
	const lintCode = "LT07"
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()

	var openParenIdx int
	var stack []int

	var err error
	tokens := stream.GetAllTokens()

	for key := range tokens {
		switch tokens[key].GetTokenType() {
		case parser.PostgreSQLParserOPEN_PAREN:
			stack = append(stack, key)
		case parser.PostgreSQLParserCLOSE_PAREN:
			if len(stack) == 0 {
				return ErrBracketsBalanceIsOff
			}

			openParenIdx, stack = stack[len(stack)-1], stack[:len(stack)-1]
			if tokens[openParenIdx].GetLine() == tokens[key].GetLine() {
				continue
			}

			if len(stack) == 0 && tokens[key].GetColumn() != 0 {
				err = multierr.Append(err, fmt.Errorf(
					errFormat,
					tokens[key].GetLine(),
					tokens[key].GetColumn()+1,
					lintCode,
					ErrExpectedLineBreak,
				))
			}
		}
	}

	return err
}
