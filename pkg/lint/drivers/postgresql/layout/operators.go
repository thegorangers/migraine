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
	*parser.BasePostgreSQLParserVisitor
}

func NewOperators(opts ...Option) *Operators {
	op := &Operators{
		opts:                        defaultOptions(),
		BasePostgreSQLParserVisitor: &parser.BasePostgreSQLParserVisitor{},
	}

	for _, opt := range opts {
		opt.apply(&op.opts)
	}

	return op
}

func (i *Operators) Lint(ctx context.Context, input string) error {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	tree := parser.NewPostgreSQLParser(stream).Root()
	result := i.Visit(tree)

	if err, ok := result.(error); ok {
		return err
	}

	return nil
}

func (i *Operators) Visit(tree antlr.ParseTree) any {
	return tree.Accept(i)
}

func (i *Operators) VisitRoot(ctx *parser.RootContext) any {
	const lintCode = "LT03"
	var err error

	if ctx.GetParser() != nil {
		if tokenStream, ok := ctx.GetParser().GetTokenStream().(*antlr.CommonTokenStream); ok {
			tokens := tokenStream.GetAllTokens()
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
		}
	}

	return err
}

// Scan hidden tokens leftward until a non-hidden or BOF. Return true if first hidden is NEWLINE.
func (i *Operators) hasHiddenNewlineToLeft(tokens []antlr.Token, idx int) bool {
	for j := idx - 1; j >= 0; j-- {
		if tokens[j].GetChannel() != antlr.TokenHiddenChannel {
			return false // reached non-hidden before newline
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
