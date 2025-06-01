package layout

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

var ErrLeadingOperator = errors.New("expected only leading near line breaks")
var ErrTrailingOperator = errors.New("expected only trailing near line breaks")

type Operators struct {
	opts options
}

func NewOperators(opts ...Option) *Operators {
	op := &Operators{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&op.opts)
	}

	return op
}

func (i *Operators) Lint(ctx context.Context, input string) error {
	const lintCode = "LT03"
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()

	var err error

	tokens := stream.GetAllTokens()
	for key := range tokens {
		if tokens[key].GetChannel() != antlr.TokenDefaultChannel {
			continue
		}

		switch tokens[key].GetTokenType() {
		case
			parser.PostgreSQLLexerPLUS,
			parser.PostgreSQLLexerMINUS,
			parser.PostgreSQLLexerSTAR,
			parser.PostgreSQLLexerSLASH,
			parser.PostgreSQLLexerPERCENT,
			parser.PostgreSQLLexerCARET,
			parser.PostgreSQLLexerLT,
			parser.PostgreSQLLexerGT,
			parser.PostgreSQLLexerEQUAL,
			parser.PostgreSQLLexerLESS_EQUALS,
			parser.PostgreSQLLexerGREATER_EQUALS,
			parser.PostgreSQLLexerNOT_EQUALS:

			leftNL := i.hasHiddenNewlineToLeft(tokens, key)
			rightNL := i.hasHiddenNewlineToRight(tokens, key)

			switch i.getLinePosition() {
			case linePositionLeading:
				if rightNL && !leftNL {
					err = multierr.Append(err, fmt.Errorf(
						errFormat,
						tokens[key].GetLine(),
						tokens[key].GetColumn()+1,
						lintCode,
						ErrLeadingOperator,
					))
				}
			case linePositionTrailing:
				if leftNL && !rightNL {
					err = multierr.Append(err, fmt.Errorf(
						errFormat,
						tokens[key].GetLine(),
						tokens[key].GetColumn()+1,
						lintCode,
						ErrTrailingOperator,
					))
				}
			}
		}
	}

	return err
}

// Scan hidden tokens leftward until a non-hidden or BOF. Return true if first hidden is NEWLINE.
func (i *Operators) hasHiddenNewlineToLeft(tokens []antlr.Token, idx int) bool {
	for j := idx - 1; j >= 0; j-- {
		if tokens[j].GetChannel() != antlr.TokenHiddenChannel {
			return false
		}
		if tokens[j].GetTokenType() == parser.PostgreSQLLexerNewline {
			return true
		}
	}

	return false
}

// Scan hidden tokens rightward until a non-hidden or EOF. Return true if first hidden is NEWLINE.
func (i *Operators) hasHiddenNewlineToRight(tokens []antlr.Token, idx int) bool {
	for j := idx + 1; j < len(tokens); j++ {
		if tokens[j].GetChannel() != antlr.TokenHiddenChannel {
			return false
		}
		if tokens[j].GetTokenType() == parser.PostgreSQLLexerNewline {
			return true
		}
	}

	return false
}

func (i *Operators) getLinePosition() string {
	if v, ok := i.opts.settings[linePositionKey].(string); ok {
		return v
	}

	return linePositionLeading
}
