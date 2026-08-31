package layout

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/antlr4-go/antlr/v4"
	"go.uber.org/multierr"

	parser "github.com/thegorangers/migraine-postgresql-grammar/pkg/postgresql"
)

// minCTENewlines is how many line breaks LT08 requires before a CTE body.
const minCTENewlines = 2

type CTENewline struct {
	opts options
}

type CTENewLineChecker struct {
	ErrorChecker
	*parser.BasePostgreSQLParserListener

	tokens antlr.TokenStream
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

	stream, tree := parseSQL(input, i.opts.logger)

	walker := antlr.NewParseTreeWalker()
	checker := &CTENewLineChecker{tokens: stream, ErrorChecker: ErrorChecker{err: nil}, BasePostgreSQLParserListener: nil}
	walker.Walk(checker, tree)

	return checker.Error()
}

// ExitWith_clause override exit with_clause
func (c *CTENewLineChecker) ExitWith_clause(ctx *parser.With_clauseContext) {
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

	if newlines < minCTENewlines {
		c.err = multierr.Append(c.err, fmt.Errorf(
			errFormat,
			ctx.GetStop().GetLine(),
			ctx.GetStop().GetColumn()+1,
			lintCode,
			ErrBlankLineAfterCTE,
		))
	}
}
