package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine/internal/pkg/antlr4/sql/postgresql"
)

type CTENewline struct {
	opts options
}

type CTEBlankLineChecker struct {
	*parser.BasePostgreSQLParserListener
	tokens antlr.TokenStream
	err    error
}

func NewCTENewline(opts ...Option) *CTENewline {
	cte := &CTENewline{
		opts: defaultOptions(),
	}

	for _, opt := range opts {
		opt.apply(&cte.opts)
	}

	return cte
}

func (i *CTENewline) Lint(ctx context.Context, input string) error {
	i.opts.logger.DebugContext(ctx, "input data", slog.String("input", input))

	is := antlr.NewInputStream(input)
	lexer := parser.NewPostgreSQLLexer(is)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	p := parser.NewPostgreSQLParser(stream)
	p.AddErrorListener(NewErrorListener(i.opts.logger))
	tree := p.Root()

	walker := antlr.NewParseTreeWalker()
	checker := &CTEBlankLineChecker{tokens: stream}
	walker.Walk(checker, tree)

	return checker.Error()
}

// ExitWith_clause override exit with_clause
func (c *CTEBlankLineChecker) ExitWith_clause(ctx *parser.With_clauseContext) {
	const lintCode = "LT08"
	newlines := 0

	for i := ctx.GetStop().GetTokenIndex() + 1; i < c.tokens.Size(); i++ {
		tok := c.tokens.Get(i)
		if tok.GetChannel() == antlr.TokenDefaultChannel {
			break
		}

		if tok.GetTokenType() == parser.PostgreSQLParserNewline {
			newlines++
		} else {
			break
		}
	}

	if newlines < 2 {
		c.err = multierr.Append(c.err, fmt.Errorf(
			errFormat,
			ctx.GetStop().GetLine(),
			ctx.GetStop().GetColumn()+1,
			lintCode,
			ErrBlankLineAfterCTE,
		))
	}
}

func (c *CTEBlankLineChecker) Error() error {
	return c.err
}
