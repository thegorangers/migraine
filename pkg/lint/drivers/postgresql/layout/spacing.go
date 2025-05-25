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

var ErrTooManySpaces = errors.New("expected only single space before function name identifier")
var ErrNeedSpaceAfterUsing = errors.New("expected single whitespace between 'USING' keyword and start bracket '('")
var ErrTrailingWhitespace = errors.New("unnecessary trailing whitespace")

type Spacing struct {
	opts options
	*parser.BasePostgreSQLParserVisitor
}

func NewSpacing(opts ...Option) *Spacing {
	s := &Spacing{
		opts:                        defaultOptions(),
		BasePostgreSQLParserVisitor: &parser.BasePostgreSQLParserVisitor{},
	}

	for _, opt := range opts {
		opt.apply(&s.opts)
	}

	return s
}

// Lint ...
// Best practice
//
// Unless an indent or preceding a comment, whitespace should be a single space.
// There should also be no trailing whitespace at the ends of lines.
// There should be a space after USING so that it’s not confused for a function.
func (i *Spacing) Lint(ctx context.Context, input string) error {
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

func (i *Spacing) Visit(tree antlr.ParseTree) any {
	return tree.Accept(i)
}

func (i *Spacing) VisitRoot(ctx *parser.RootContext) any {
	const lintCode = "LT01"

	var err error
	if ctx.GetParser() != nil {
		if tokenStream, ok := ctx.GetParser().GetTokenStream().(*antlr.CommonTokenStream); ok {
			tokens := tokenStream.GetAllTokens()
			for key := range tokens {
				switch tokens[key].GetTokenType() {
				case parser.PostgreSQLLexerWhitespace:
					text := tokens[key].GetText()

					if key > 0 && tokens[key-1].GetChannel() == antlr.TokenHiddenChannel &&
						tokens[key-1].GetTokenType() == parser.PostgreSQLLexerNewline {
						continue
					}
					if len(text) > 1 {
						err = multierr.Append(err, fmt.Errorf(errFormat, tokens[key].GetLine(), tokens[key].GetColumn()+1, lintCode, ErrTooManySpaces))
					}
					if key+1 < len(tokens) &&
						tokens[key+1].GetChannel() == antlr.TokenHiddenChannel &&
						tokens[key+1].GetTokenType() == parser.PostgreSQLLexerNewline {
						err = multierr.Append(err, fmt.Errorf(errFormat, tokens[key].GetLine(), tokens[key].GetColumn()+1, lintCode, ErrTrailingWhitespace))
					}
				case parser.PostgreSQLLexerOPEN_PAREN:
					if key > 0 && len(tokens) > 0 && tokens[key-1].GetTokenType() == parser.PostgreSQLLexerUSING {
						err = multierr.Append(err, fmt.Errorf(errFormat, tokens[key].GetLine(), tokens[key].GetColumn()+1, lintCode, ErrNeedSpaceAfterUsing))
					}
				}
			}
		}
	}

	return err
}
