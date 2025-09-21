package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

type Spacing struct {
	opts options
}

type SpacingChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener
	tokens antlr.TokenStream
}

func NewSpacing(opts ...Option) *Spacing {
	s := &Spacing{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&s.opts)
	}

	return s
}

// Lint ...
// TODO Проверку на отступы нужно сделать внутри SELECT
// Best practice
//
// Unless an indent or preceding a comment, whitespace should be a single space.
// There should also be no trailing whitespace at the ends of lines.
// There should be a space after USING so that it’s not confused for a function.
func (i *Spacing) Lint(ctx context.Context, input string) error {
	return nil

	// TODO refactor
	const lintCode = "LT01"
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	p := parser.NewPostgreSQLParser(stream)
	p.AddErrorListener(NewErrorListener(i.opts.logger))
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &SpacingChecker{
		tokens: stream,
	}
	walker.Walk(checker, tree)

	return checker.Error()

	stream.Fill()

	var err error
	tokens := stream.GetAllTokens()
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

	return err
}
